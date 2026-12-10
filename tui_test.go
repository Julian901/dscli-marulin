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
