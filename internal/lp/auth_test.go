package lp

import (
	"context"
	"github.com/chromedp/chromedp"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStableSessionPersistsAndLogoutDetectedImmediately(t *testing.T) {
	if os.Getenv("DSCLI_DESKTOP_TEST") != "1" {
		t.Skip("desktop browser integration")
	}
	t.Setenv("DSCLI_PROFILE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/sign_in" {
			w.Write([]byte(`<input type="password"><script>setTimeout(()=>location.href='/chat',900)</script>`))
			return
		}
		w.Write([]byte(`<textarea></textarea><input type="password" style="display:none">`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	c := NewClient(ctx)
	tab, err := c.session.ensureTab(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = chromedp.Run(tab, chromedp.Navigate(server.URL+"/chat"), chromedp.Evaluate(`localStorage.setItem('fixture-auth','persisted');document.cookie='fixture=saved;max-age=3600;path=/'`, nil)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	c = NewClient(ctx)
	defer c.Close()
	tab, err = c.session.ensureTab(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var auth, cookie string
	if err = chromedp.Run(tab, chromedp.Navigate(server.URL+"/chat"), chromedp.Evaluate(`localStorage.getItem('fixture-auth')`, &auth), chromedp.Evaluate(`document.cookie`, &cookie)); err != nil || auth != "persisted" || !strings.Contains(cookie, "fixture=saved") {
		t.Fatalf("session did not survive restart: %q %q %v", auth, cookie, err)
	}
	var state string
	start := time.Now()
	if err = chromedp.Run(tab, chromedp.Navigate(server.URL+"/sign_in"), chromedp.Evaluate(jsChatReadyState, &state)); err != nil || state != "login" || time.Since(start) > time.Second {
		t.Fatalf("login must be recognized immediately, even with unrecognized form classes: %s %v", state, err)
	}
	if err = chromedp.Run(tab, chromedp.ActionFunc(ensureSession)); err != nil {
		t.Fatal(err)
	}
}

func TestScopedReplyIgnoresOlderShellBlocks(t *testing.T) {
	if os.Getenv("DSCLI_DESKTOP_TEST") != "1" {
		t.Skip("desktop browser integration")
	}
	t.Setenv("DSCLI_PROFILE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<textarea></textarea>
 <div class="ds-message">Old user</div><div class="ds-message"><div class="ds-assistant-message-main-content"><pre><code>&lt;shell&gt;OLD_COMMAND&lt;/shell&gt;</code></pre></div></div>
 <div class="ds-message">Rendered message without original Markdown [dscli_turn:abc123]</div><div class="ds-message"><div class="ds-assistant-message-main-content"><pre><code>&lt;shell&gt;NEW_COMMAND&lt;/shell&gt;</code></pre></div></div>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := NewClient(ctx)
	defer c.Close()
	tab, err := c.session.ensureTab(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	err = chromedp.Run(tab, chromedp.Navigate(server.URL), chromedp.ActionFunc(func(ctx context.Context) error {
		text = assistantTextAfterMessage(ctx, "## Original Markdown\n[dscli_turn:abc123]")
		return nil
	}))
	if err != nil || !strings.Contains(text, "NEW_COMMAND") || strings.Contains(text, "OLD_COMMAND") {
		t.Fatalf("wrong round extracted: %q %v", text, err)
	}
}
