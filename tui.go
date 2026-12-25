package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/Julian901/dscli-marulin/internal/lp"
	"github.com/Julian901/dscli-marulin/internal/version"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type uiEntry struct {
	role, text string
	reasoning  []string
}
type uiEvent struct {
	id    int64
	event lp.Event
}
type uiDone struct {
	id     int64
	result lp.WebChatResult
	chat   *lp.ConversationInfo
	chats  []lp.ConversationInfo
	err    error
	kind   string
}
type uiPaste struct {
	paste clipboardPaste
	err   error
}
type chatUI struct {
	ctx           context.Context
	client        *lp.Client
	editor        textarea.Model
	viewport      viewport.Model
	spinner       spinner.Model
	entries       []uiEntry
	reasoning     []string
	expanded      int // -2 closed, -1 active request, otherwise entry index
	reasonRows    map[int]int
	choices       []lp.ConversationInfo
	images        *chatInput
	events        chan uiEvent
	sequence      *atomic.Int64
	id            int64
	busy          bool
	status, keep  string
	cancel        context.CancelFunc
	width, height int
	workspace     string
	content       []string // rendered history lines
	selection     textSelection
	toast         string
	toastID       int
}

var accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aa9a3"))
var muted = lipgloss.NewStyle().Foreground(lipgloss.Color("#89939c"))

func newChatUI(ctx context.Context) chatUI {
	editor := textarea.New()
	editor.SetPromptFunc(2, func(line int) string {
		if line == 0 {
			return "❯ "
		}
		return "  "
	})
	editor.Placeholder = "Напишите сообщение…"
	editor.ShowLineNumbers = false
	editor.CharLimit = 155000
	editor.SetHeight(3)
	editor.SetWidth(90)
	editor.Focus()
	editor.KeyMap.InsertNewline.SetKeys("alt+enter", "ctrl+j")
	editor.KeyMap.Paste.SetEnabled(false)
	events := make(chan uiEvent, 128)
	seq := &atomic.Int64{}
	client := lp.NewClient(lp.WithEvents(ctx, func(event lp.Event) {
		select {
		case events <- uiEvent{seq.Load(), event}:
		case <-ctx.Done():
		}
	}))
	m := chatUI{ctx: ctx, client: client, editor: editor, viewport: viewport.New(90, 18), spinner: spinner.New(spinner.WithSpinner(spinner.Dot)), images: newChatInput(), events: events, sequence: seq, expanded: -2, width: 90, height: 26, status: "Готов", reasonRows: map[int]int{}}
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	m.workspace = cwd
	if rest, ok := strings.CutPrefix(cwd, home); ok && home != "" && (rest == "" || rest[0] == '/') {
		m.workspace = "~" + rest
	}
	m.refresh(false)
	return m
}
func (m chatUI) Init() tea.Cmd { return tea.Batch(textarea.Blink, m.waitEvent()) }
func (m chatUI) waitEvent() tea.Cmd {
	return func() tea.Msg {
		select {
		case e := <-m.events:
			return e
		case <-m.ctx.Done():
			return tea.Quit()
		}
	}
}
func (m *chatUI) refresh(bottom bool) {
	var lines []string
	m.reasonRows = map[int]int{}
	if len(m.entries) == 0 && !m.busy {
		lines = append(lines, mascot, "", "/resume — выбрать чат · /new — начать новый")
	}
	addReason := func(blocks []string, index int) {
		if len(blocks) == 0 {
			return
		}
		arrow := "▶"
		if m.expanded == index {
			arrow = "▼"
		}
		row := len(strings.Split(strings.Join(lines, "\n"), "\n"))
		if len(lines) == 0 {
			row = 0
		}
		m.reasonRows[row] = index
		lines = append(lines, muted.Render(arrow+" Reasoning · Tab или щелчок по стрелке"))
		if m.expanded == index {
			lines = append(lines, muted.Width(max(12, m.width-2)).Render(safeText(strings.Join(blocks, "\n\n"))))
		}
	}
	for i, e := range m.entries {
		label := e.role
		if label == "user" {
			label = "Вы"
		}
		if label == "assistant" {
			label = "DeepSeek"
		}
		lines = append(lines, accent.Bold(true).Render(label))
		addReason(e.reasoning, i)
		lines = append(lines, lipgloss.NewStyle().Width(max(12, m.width-2)).Render(safeText(e.text)), "")
	}
	if m.busy {
		addReason(m.reasoning, -1)
	}
	content := strings.Join(lines, "\n")
	m.content = strings.Split(content, "\n")
	m.viewport.SetContent(content)
	// Rows move when the history changes; a finished highlight would point at other text.
	if !m.selection.pressed {
		m.selection = textSelection{}
	}
	if bottom {
		m.viewport.GotoBottom()
	}
}
func (m *chatUI) toggleReason() {
	index := -1
	if !m.busy {
		index = -2
		for i := len(m.entries) - 1; i >= 0; i-- {
			if len(m.entries[i].reasoning) > 0 {
				index = i
				break
			}
		}
	}
	if index == -2 {
		return
	}
	if m.expanded == index {
		m.expanded = -2
	} else {
		m.expanded = index
	}
	m.refresh(false)
}
func appendReason(blocks []string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return blocks
	}
	if len(blocks) > 0 {
		last := blocks[len(blocks)-1]
		if last == text {
			return blocks
		}
		if strings.HasPrefix(text, last) {
			blocks[len(blocks)-1] = text
			return blocks
		}
	}
	return append(blocks, text)
}
func (m *chatUI) start(kind, text string, files []string) tea.Cmd {
	m.id = m.sequence.Add(1)
	m.busy = true
	m.status = "Думаю…"
	m.reasoning = nil
	m.expanded = -2
	request, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	id, keep, client := m.id, m.keep, m.client
	m.refresh(true)
	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		defer cancel()
		switch kind {
		case "list":
			chats, err := client.Chats(request)
			return uiDone{id: id, chats: chats, err: err, kind: kind}
		case "load":
			chat, err := client.LoadContext(request, text)
			return uiDone{id: id, chat: &chat, err: err, kind: kind}
		default:
			result, err := client.Send(request, text, lp.WebChatOptions{Keep: keep, Role: "dev", Attachments: files})
			if err != nil {
				client.Stop()
				if url := client.CurrentURL(); url != "" {
					result.URL = url
					_ = client.Remember(url, "", text, "")
				}
			}
			if err == nil && result.URL != "" {
				_ = client.Remember(result.URL, "", text, result.Content)
			}
			return uiDone{id: id, result: result, err: err, kind: kind}
		}
	})
}
func (m chatUI) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.editor.SetWidth(max(12, m.width))
		m.viewport.Width = max(12, m.width)
		m.viewport.Height = max(2, m.height-9)
		m.refresh(false)
		return m, nil
	case uiEvent:
		if msg.id == m.id {
			if msg.event.Kind == "status" {
				m.status = msg.event.Text
			}
			if msg.event.Kind == "reasoning" {
				m.reasoning = appendReason(m.reasoning, msg.event.Text)
				if !m.busy && len(m.entries) > 0 && m.entries[len(m.entries)-1].role == "assistant" {
					m.entries[len(m.entries)-1].reasoning = m.reasoning
				}
				m.refresh(false)
			}
		}
		return m, m.waitEvent()
	case uiDone:
		if msg.id != m.id || !m.busy {
			return m, nil
		}
		m.busy = false
		m.cancel = nil
		m.status = "Готов"
		if msg.result.URL != "" {
			m.keep = msg.result.URL
		}
		// The local list is usable even when the browser or the site is not.
		localList := msg.kind == "list" && len(msg.chats) > 0
		if msg.err != nil {
			m.entries = append(m.entries, uiEntry{role: "Состояние", text: "Ошибка: " + msg.err.Error(), reasoning: m.reasoning})
			if !localList {
				m.refresh(true)
				return m, nil
			}
		}
		switch msg.kind {
		case "list":
			m.choices = msg.chats
			if len(m.choices) > 20 {
				m.choices = m.choices[:20]
			}
			var rows []string
			for i, chat := range m.choices {
				title := chat.Title
				if title == "" {
					title = chat.ID
				}
				rows = append(rows, fmt.Sprintf("%d. %s", i+1, title))
			}
			if len(rows) == 0 {
				rows = []string{"Нет сохранённых чатов."}
			} else {
				rows = append(rows, "\nВведите номер чата или 0 для отмены.")
			}
			m.entries = append(m.entries, uiEntry{role: "Последние чаты", text: strings.Join(rows, "\n")})
		case "load":
			if msg.chat != nil {
				m.keep = msg.chat.URL
				m.entries = nil
				m.choices = nil
				title := msg.chat.Title
				if title == "" {
					title = msg.chat.ID
				}
				m.entries = append(m.entries, uiEntry{role: "Открыт чат", text: title})
				recent := msg.chat.Messages
				if len(recent) > 4 {
					recent = recent[len(recent)-4:]
				}
				for _, entry := range recent {
					m.entries = append(m.entries, uiEntry{role: entry.Role, text: entry.Text})
				}
			}
		default:
			m.reasoning = appendReason(m.reasoning, msg.result.Reasoning)
			m.entries = append(m.entries, uiEntry{role: "assistant", text: msg.result.Content, reasoning: m.reasoning})
		}
		m.expanded = -2
		m.refresh(true)
		return m, nil
	case uiPaste:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		text := msg.paste.Text
		if msg.paste.Image != "" {
			m.images.counter++
			marker := fmt.Sprintf("[Image %d]", m.images.counter)
			m.images.images[marker] = msg.paste.Image
			text = marker + " "
		}
		m.editor.InsertString(text)
		return m, nil
	case tea.MouseMsg:
		return m.mouse(msg)
	case uiCopied:
		return m.copied(msg)
	case uiToastExpired:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil
	case spinner.TickMsg:
		if m.busy {
			m.spinner, cmd = m.spinner.Update(msg)
		}
		return m, cmd
	case tea.KeyMsg:
		m.selection = textSelection{}
		switch msg.String() {
		case "ctrl+d", "ctrl+q":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "ctrl+c":
			if m.cancel != nil {
				m.cancel()
				m.status = "Останавливаю…"
			} else {
				m.editor.Reset()
			}
			return m, nil
		case "tab":
			m.toggleReason()
			return m, nil
		case "right":
			if m.editor.Value() == "" {
				m.toggleReason()
				return m, nil
			}
		case "left", "esc":
			if m.editor.Value() == "" && m.expanded != -2 {
				m.expanded = -2
				m.refresh(false)
				return m, nil
			}
		case "pgup", "pgdown", "ctrl+up", "ctrl+down":
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		case "ctrl+v":
			return m, func() tea.Msg { paste, err := readClipboard(); return uiPaste{paste, err} }
		case "enter":
			if m.busy {
				return m, nil
			}
			raw := strings.TrimSpace(m.editor.Value())
			if raw == "" {
				return m, nil
			}
			m.editor.Reset()
			if len(m.choices) > 0 && strings.HasPrefix(raw, "/") {
				m.choices = nil // a command cancels the selection
			}
			if len(m.choices) > 0 {
				if raw == "0" {
					m.choices = nil
					return m, nil
				}
				n, err := strconv.Atoi(raw)
				if err != nil || n < 1 || n > len(m.choices) {
					m.status = "Введите номер чата или 0."
					m.editor.SetValue(raw) // do not lose a typed message
					return m, nil
				}
				cmd = m.start("load", m.choices[n-1].URL, nil)
				return m, cmd
			}
			switch raw {
			case "/exit", "/quit":
				return m, tea.Quit
			case "/new":
				m.keep = ""
				m.entries = nil
				m.reasoning = nil
				m.expanded = -2
				m.refresh(false)
				return m, nil
			case "/resume":
				return m, m.start("list", "", nil)
			case "/resume last":
				return m, m.start("load", "last", nil)
			case "/help":
				m.entries = append(m.entries, uiEntry{role: "Команды", text: "/resume — выбор чата; /resume last — последний; /new — новый; /exit — выход.\nTab / стрелка / щелчок — раскрыть Reasoning. Ctrl+V — картинка или текст. Выделение мышью копирует. PgUp/PgDn — история."})
				m.refresh(true)
				return m, nil
			}
			if strings.HasPrefix(raw, "/") {
				m.status = "Неизвестная команда. /help — список команд."
				return m, nil
			}
			text, files := m.images.attachments(raw)
			m.entries = append(m.entries, uiEntry{role: "user", text: raw})
			cmd = m.start("send", text, files)
			return m, cmd
		}
	}
	m.editor, cmd = m.editor.Update(message)
	return m, cmd
}
func (m chatUI) screen() string {
	header := accent.Bold(true).Render("dscli · Marulin "+version.Version) + "\n" + muted.MaxWidth(m.width).Render(m.workspace+" · webchat")
	status := m.status
	if m.busy {
		status = m.spinner.View() + " " + status
	}
	footer := "Enter отправить · Выделение мышью копирует · Ctrl+V картинка · Tab Reasoning · PgUp/PgDn история · Ctrl+D выход"
	return header + "\n" + m.viewport.View() + "\n" + muted.MaxWidth(m.width).Render(status) + "\n" + m.editor.View() + "\n" + muted.MaxWidth(m.width).Render(footer)
}
func interactive(ctx context.Context) error {
	if !isTerminal(os.Stdin) {
		return fmt.Errorf("для чата нужен терминал; используйте dscli webchat \"сообщение\"")
	}
	base, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newChatUI(base)
	defer m.client.Close()
	lp.SetDiagnostics(false)
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(base)).Run()
	return err
}
