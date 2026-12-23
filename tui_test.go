package main

import (
	"context"
	"github.com/Julian901/dscli-marulin/internal/lp"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestReasoningCanOpenAndCloseWithoutDuplicatingAnswer(t *testing.T) {
	m := newChatUI(context.Background())
	defer m.client.Close()
	m.entries = []uiEntry{{role: "assistant", text: "FINAL_ONCE", reasoning: []string{"HIDDEN_REASONING"}}}
	m.refresh(false)
	if strings.Contains(m.View(), "HIDDEN_REASONING") {
		t.Fatal("reasoning must be collapsed by default")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(chatUI)
	if !strings.Contains(m.View(), "HIDDEN_REASONING") {
		t.Fatal("Tab must expand reasoning")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(chatUI)
	if strings.Contains(m.View(), "HIDDEN_REASONING") || strings.Count(m.View(), "FINAL_ONCE") != 1 {
		t.Fatal("collapse must replace the panel, not duplicate the answer")
	}
}
func TestReasoningMouseArrow(t *testing.T) {
	m := newChatUI(context.Background())
	defer m.client.Close()
	m.entries = []uiEntry{{role: "assistant", text: "Answer", reasoning: []string{"REASON"}}}
	m.refresh(false)
	for row := range m.reasonRows {
		next, _ := m.Update(tea.MouseMsg{X: 0, Y: row + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		next, _ = next.(chatUI).Update(tea.MouseMsg{X: 0, Y: row + 2, Button: tea.MouseButtonNone, Action: tea.MouseActionRelease})
		m = next.(chatUI)
		break
	}
	if m.expanded != 0 {
		t.Fatal("click must expand the selected reasoning panel")
	}
}
func TestAsyncDoneOnlyAddsOneAnswer(t *testing.T) {
	m := newChatUI(context.Background())
	defer m.client.Close()
	m.id = 1
	m.busy = true
	done := uiDone{id: 1, result: lp.WebChatResult{Content: "ONLY_ONE"}, kind: "send"}
	next, _ := m.Update(done)
	m = next.(chatUI)
	next, _ = m.Update(done)
	m = next.(chatUI)
	if len(m.entries) != 1 {
		t.Fatal("duplicate completion appended another answer")
	}
}
func TestStatusDoesNotAppendLogLines(t *testing.T) {
	m := newChatUI(context.Background())
	defer m.client.Close()
	m.id = 1
	m.busy = true
	for _, text := range []string{"working", "login required", "waiting"} {
		next, _ := m.Update(uiEvent{id: 1, event: lp.Event{Kind: "status", Text: text}})
		m = next.(chatUI)
	}
	if len(m.entries) != 0 || m.status != "waiting" {
		t.Fatal("status must update in place")
	}
}
func TestMouseSelectionCopiesText(t *testing.T) {
	old := clipboardWrite
	defer func() { clipboardWrite = old }()
	var copied string
	clipboardWrite = func(_ context.Context, text string) error { copied = text; return nil }
	m := newChatUI(context.Background())
	defer m.client.Close()
	m.entries = []uiEntry{{role: "assistant", text: "Привет мир\nвторая строка"}}
	m.refresh(false)
	// Screen rows: 0-1 header, 2 role label, 3-4 answer. Cell 7 is the "м" of "мир".
	var cmd tea.Cmd
	var next tea.Model = m
	for _, event := range []tea.MouseMsg{
		{X: 7, Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress},
		{X: 5, Y: 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion},
		{X: 5, Y: 4, Button: tea.MouseButtonNone, Action: tea.MouseActionRelease},
	} {
		next, cmd = next.Update(event)
	}
	if cmd == nil {
		t.Fatal("releasing a selection must copy it")
	}
	next, _ = next.Update(cmd())
	if copied != "мир\nвторая" {
		t.Fatalf("copied %q", copied)
	}
	if first := strings.Split(next.View(), "\n")[0]; !strings.Contains(first, "Скопировано") {
		t.Fatalf("notice missing at the top: %q", first)
	}
}
