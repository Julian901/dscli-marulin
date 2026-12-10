package lp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestUserInstalledStableChromePreferred(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DSCLI_CHROME_PATH", "")
	path := filepath.Join(home, ".local/share/dscli-marulin/chrome/opt/google/chrome/chrome")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := findChrome()
	if err != nil || got != path {
		t.Fatal(got, err)
	}
}

// Opt in on a machine with a graphical desktop and Chrome installed. Uses a
// disposable profile and a local page; never opens the user's DeepSeek account.
func TestDesktopBrowserSession(t *testing.T) {
	if os.Getenv("DSCLI_TEST_DESKTOP_BROWSER") != "1" {
		t.Skip("set DSCLI_TEST_DESKTOP_BROWSER=1 to test desktop Chrome")
	}
	if !desktopAvailable() {
		t.Fatal("a graphical desktop is required")
	}
	t.Setenv("DSCLI_PROFILE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!doctype html><title>Browser session fixture</title>"))
	}))
	defer server.Close()
	for attempt := 0; attempt < 2; attempt++ {
		func() {
			parent, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			allocator, closeAllocator, err := NewChromium(parent)
			if err != nil {
				t.Fatal(err)
			}
			defer closeAllocator()
			ctx, cancel := chromedp.NewContext(allocator)
			defer cancel()
			defer func() {
				if err := chromedp.Cancel(ctx); err != nil {
					t.Error(err)
				}
			}()
			var state struct {
				Webdriver bool   `json:"webdriver"`
				UA        string `json:"ua"`
				Cookie    string `json:"cookie"`
				Stored    string `json:"stored"`
			}
			if err := chromedp.Run(ctx, chromedp.Navigate(server.URL), chromedp.Evaluate(`({webdriver:navigator.webdriver,ua:navigator.userAgent,cookie:document.cookie,stored:localStorage.getItem('session-fixture')||''})`, &state)); err != nil {
				t.Fatal(err)
			}
			if state.Webdriver || strings.Contains(state.UA, "HeadlessChrome") {
				t.Fatalf("unexpected desktop browser signals: %+v", state)
			}
			if attempt == 0 {
				if err := chromedp.Run(ctx, chromedp.Evaluate(`document.cookie='session_fixture=kept; Max-Age=3600; SameSite=Lax'; localStorage.setItem('session-fixture','kept')`, nil)); err != nil {
					t.Fatal(err)
				}
			} else if !strings.Contains(state.Cookie, "session_fixture=kept") || state.Stored != "kept" {
				t.Fatalf("session lost after restart: %+v", state)
			}
			var sandbox string
			if err := chromedp.Run(ctx, chromedp.Navigate("chrome://sandbox"), chromedp.Text("body", &sandbox)); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(sandbox, "You are adequately sandboxed") {
				t.Fatalf("sandbox inactive: %s", sandbox)
			}
			t.Logf("launch %d: webdriver=%v, sandbox active, persistent profile checked", attempt+1, state.Webdriver)
		}()
	}
}
func TestExplicitBrowserPathRespected(t *testing.T) {
	t.Setenv("DSCLI_CHROME_PATH", "/my/browser")
	got, err := findChrome()
	if err != nil || got != "/my/browser" {
		t.Fatal(got, err)
	}
}
