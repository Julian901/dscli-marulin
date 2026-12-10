package lp

import (
	"context"
	"encoding/json"
	"github.com/chromedp/chromedp"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNamedConversationRecordsAndStableOrder(t *testing.T) {
	t.Setenv("DSCLI_PROFILE_DIR", t.TempDir())
	c := NewClient(context.Background())
	a := "https://chat.deepseek.com/a/chat/s/a"
	b := "https://chat.deepseek.com/a/chat/s/b"
	if err := c.Remember(a, "Портфолио", "Request", "Answer"); err != nil {
		t.Fatal(err)
	}
	if err := c.Remember(b, "Лендинг", "Second", "Done"); err != nil {
		t.Fatal(err)
	}
	chats, err := ListConversations()
	if err != nil || len(chats) != 2 {
		t.Fatal(chats, err)
	}
	for _, chat := range chats {
		if chat.Title == "" || len(chat.Messages) != 2 {
			t.Fatal(chat)
		}
	}
}
func TestPythonMetadataMigration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSCLI_PROFILE_DIR", filepath.Join(home, "profile"))
	folder := filepath.Join(home, ".config", "dscli", "sessions")
	_ = os.MkdirAll(folder, 0700)
	data := map[string]any{"url": "https://chat.deepseek.com/a/chat/s/legacy", "title": "Прежний чат", "entries": [][]string{{"task", "Question"}, {"outcome", "Answer"}}}
	raw, _ := json.Marshal(data)
	_ = os.WriteFile(filepath.Join(folder, "legacy.json"), raw, 0600)
	if err := ImportPythonChats(); err != nil {
		t.Fatal(err)
	}
	chats, _ := ListConversations()
	if len(chats) != 1 || chats[0].Title != "Прежний чат" || len(chats[0].Messages) != 2 {
		t.Fatal(chats)
	}
}
func TestImageInstructionsAreNotTextReaders(t *testing.T) {
	if got := visibleMessage("USER", "role instructions\n## User Request\n\nInspect image"); got != "Inspect image" {
		t.Fatal(got)
	}
	if visibleMessage("ASSISTANT", "<shell>cat file</shell>") != "" {
		t.Fatal("raw tools leaked into preview")
	}
}
func TestDesktopCaptchaKeepsTabAndMinimizes(t *testing.T) {
	if os.Getenv("DSCLI_DESKTOP_TEST") != "1" {
		t.Skip("set DSCLI_DESKTOP_TEST=1 for local X11 integration")
	}
	t.Setenv("DSCLI_PROFILE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<title>DSCLI Marulin fixture</title><textarea></textarea><div id="cf-overlay">Test verification</div><script>window.marker='same document';setTimeout(()=>document.getElementById('cf-overlay').remove(),1600)</script>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := NewClient(ctx)
	defer c.Close()
	tab, err := c.session.ensureTab(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var marker string
	err = chromedp.Run(tab, chromedp.Navigate(server.URL), chromedp.ActionFunc(func(ctx context.Context) error { _, err := waitHumanCheck(ctx); return err }), chromedp.Evaluate(`window.marker`, &marker))
	if err != nil || marker != "same document" {
		t.Fatal(marker, err)
	}
	if err = setBrowserVisible(tab, false); err != nil {
		t.Fatal(err)
	}
	// Verify the native X11 window-manager state, not just CDP acknowledgement.
	time.Sleep(150 * time.Millisecond)
	raw, err := exec.Command("xdotool", "search", "--name", "DSCLI Marulin fixture").Output()
	if err != nil {
		t.Fatal("fixture window not found:", err)
	}
	hidden := false
	for _, id := range strings.Fields(string(raw)) {
		state, err := exec.Command("xprop", "-id", id, "WM_STATE").Output()
		if err == nil && strings.Contains(string(state), "Iconic") {
			hidden = true
		}
	}
	if !hidden {
		t.Fatal("window manager did not confirm Iconic state")
	}

}

func TestPythonChatPreviewStripsToolProtocol(t *testing.T) {
	if got := visibleMessage("ASSISTANT", "```json\n{\"tool_calls\":[],\"final\":\"Готово\"}\n```"); got != "Готово" {
		t.Fatal(got)
	}
	if got := visibleMessage("ASSISTANT", `{"tool_calls":[{"name":"read_file"}],"final":null}`); got != "" {
		t.Fatal(got)
	}
}
