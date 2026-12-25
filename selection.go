package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The chat captures the mouse, so the terminal cannot select text by itself:
// selection, highlight and copy are done here.

const headerRows = 2

const toastDuration = 1500 * time.Millisecond

// point addresses a cell of the document: header, the whole chat history
// (not only its visible part), then status, editor and footer.
type point struct{ row, col int }

type textSelection struct {
	anchor, head    point
	pressed, active bool
}

type uiCopied struct {
	count int
	err   error
}

type uiToastExpired struct{ id int }

var toastStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#101418")).Background(lipgloss.Color("#8aa9a3")).Bold(true)

var clipboardWrite = func(ctx context.Context, text string) error {
	name, args := "xclip", []string{"-selection", "clipboard", "-i"}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		name, args = "wl-copy", nil
	}
	// Run, not Output: both tools leave a child behind that serves the
	// clipboard, and waiting for its stdout would hang.
	command := exec.CommandContext(ctx, name, args...)
	command.Stdin = strings.NewReader(text)
	return command.Run()
}

func copyText(text string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		return uiCopied{utf8.RuneCountInString(text), clipboardWrite(ctx, text)}
	}
}

func (m chatUI) documentLines() []string {
	screen := strings.Split(m.screen(), "\n")
	bottom := min(len(screen), headerRows+m.viewport.Height)
	lines := append([]string{}, screen[:headerRows]...)
	lines = append(lines, m.content...)
	return append(lines, screen[bottom:]...)
}

func (m chatUI) documentRow(y int) int {
	switch {
	case y < headerRows:
		return y
	case y < headerRows+m.viewport.Height:
		return y - headerRows + m.viewport.YOffset + headerRows
	default:
		return y - m.viewport.Height + len(m.content)
	}
}

// dragPoint keeps a selection that started in the history inside the history,
// scrolling it when the pointer leaves the viewport.
func (m *chatUI) dragPoint(x, y int) point {
	first, last := headerRows, headerRows+len(m.content)-1
	if m.selection.anchor.row >= first && m.selection.anchor.row <= last {
		if y < headerRows {
			m.viewport.ScrollUp(1)
			y, x = headerRows, 0
		} else if y >= headerRows+m.viewport.Height {
			m.viewport.ScrollDown(1)
			y, x = headerRows+m.viewport.Height-1, m.width
		}
		return point{min(m.documentRow(y), last), max(0, x)}
	}
	return point{m.documentRow(y), max(0, x)}
}

func (s textSelection) bounds() (point, point) {
	if s.head.row < s.anchor.row || (s.head.row == s.anchor.row && s.head.col < s.anchor.col) {
		return s.head, s.anchor
	}
	return s.anchor, s.head
}

// span returns the selected cells [left, right) of a document row.
func (s textSelection) span(row, width int) (int, int, bool) {
	from, to := s.bounds()
	if !s.active || row < from.row || row > to.row {
		return 0, 0, false
	}
	left, right := 0, width
	if row == from.row {
		left = min(from.col, width)
	}
	if row == to.row {
		right = min(to.col+1, width)
	}
	return left, max(left, right), true
}

func (m chatUI) selectedText() string {
	var picked []string
	for row, line := range m.documentLines() {
		plain := ansi.Strip(line)
		if left, right, ok := m.selection.span(row, ansi.StringWidth(plain)); ok {
			picked = append(picked, strings.TrimRight(ansi.Cut(plain, left, right), " "))
		}
	}
	return strings.Trim(strings.Join(picked, "\n"), "\n")
}

func (m chatUI) View() string {
	lines := strings.Split(m.screen(), "\n")
	for y, line := range lines {
		// Blank rows under a short history are not part of the document.
		if y >= headerRows+len(m.content)-m.viewport.YOffset && y < headerRows+m.viewport.Height {
			continue
		}
		width := ansi.StringWidth(line)
		if left, right, ok := m.selection.span(m.documentRow(y), width); ok && right > left {
			lines[y] = ansi.Cut(line, 0, left) + "\x1b[0;7m" + ansi.Strip(ansi.Cut(line, left, right)) + "\x1b[0m" + ansi.Cut(line, right, width)
		}
	}
	if m.toast != "" {
		toast := toastStyle.Render(" " + m.toast + " ")
		room := max(0, m.width-ansi.StringWidth(toast))
		left := ansi.Truncate(lines[0], room, "")
		lines[0] = left + strings.Repeat(" ", room-ansi.StringWidth(left)) + toast
	}
	return strings.Join(lines, "\n")
}

func (m chatUI) showToast(text string) (chatUI, tea.Cmd) {
	m.toast = text
	m.toastID++
	id := m.toastID
	return m, tea.Tick(toastDuration, func(time.Time) tea.Msg { return uiToastExpired{id} })
}

func (m chatUI) copied(msg uiCopied) (chatUI, tea.Cmd) {
	if msg.err != nil {
		return m.showToast("Не скопировано: нужен xclip или wl-clipboard")
	}
	return m.showToast(fmt.Sprintf("✓ Скопировано: %d симв.", msg.count))
}

func (m chatUI) mouse(msg tea.MouseMsg) (chatUI, tea.Cmd) {
	switch {
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		at := point{m.documentRow(msg.Y), max(0, msg.X)}
		m.selection = textSelection{anchor: at, head: at, pressed: true}
		return m, nil
	case msg.Action == tea.MouseActionMotion && m.selection.pressed:
		m.selection.head = m.dragPoint(msg.X, msg.Y)
		m.selection.active = m.selection.active || m.selection.head != m.selection.anchor
		return m, nil
	case msg.Action == tea.MouseActionRelease && m.selection.pressed:
		m.selection.pressed = false
		if m.selection.active {
			if text := m.selectedText(); text != "" {
				return m, copyText(text)
			}
			return m, nil
		}
		// A click without dragging opens or closes the reasoning under it.
		if index, ok := m.reasonRows[m.selection.anchor.row-headerRows]; ok {
			if m.expanded == index {
				m.expanded = -2
			} else {
				m.expanded = index
			}
			m.refresh(false)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}
