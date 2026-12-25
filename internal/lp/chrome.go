package lp

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nanjj/clog"

	"github.com/chromedp/chromedp"
)

// findChrome locates a Chrome/Chromium binary on the system.
func findChrome() (string, error) {
	if path := os.Getenv("DSCLI_CHROME_PATH"); path != "" {
		return path, nil
	}
	for _, name := range []string{
		"google-chrome-stable",
		"google-chrome",
		"chromium",
		"chromium-browser",
		"chrome",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	home, _ := os.UserHomeDir()
	stable := filepath.Join(home, ".local", "share", "dscli-marulin", "chrome", "opt", "google", "chrome", "chrome")
	if info, err := os.Stat(stable); err == nil && !info.IsDir() {
		return stable, nil
	}
	for _, pattern := range []string{"chromium-*/chrome-linux64/chrome", "chromium-*/chrome-linux/chrome"} {
		matches, _ := filepath.Glob(filepath.Join(home, ".cache", "ms-playwright", pattern))
		if len(matches) > 0 {
			return newestPlaywrightChrome(matches), nil
		}
	}
	return "", fmt.Errorf("Chrome/Chromium not found; install Chromium or set DSCLI_CHROME_PATH")
}

// newestPlaywrightChrome picks the highest revision: as text "chromium-999"
// sorts after "chromium-1200", so the last match is not always the newest.
func newestPlaywrightChrome(paths []string) string {
	best, bestRevision := paths[0], -1
	for _, path := range paths {
		folder := filepath.Base(filepath.Dir(filepath.Dir(path)))
		if revision, err := strconv.Atoi(strings.TrimPrefix(folder, "chromium-")); err == nil && revision > bestRevision {
			best, bestRevision = path, revision
		}
	}
	return best
}

// chromeUserDataDir returns the persistent Chrome user data directory
// shared by login and webchat so cookies survive across sessions.
func chromeUserDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法获取用户目录: %w", err)
	}
	dir := os.Getenv("DSCLI_PROFILE_DIR")
	if dir == "" {
		legacy := filepath.Join(home, ".config", "dscli", "profile")
		if info, err := os.Stat(legacy); err == nil && info.IsDir() {
			dir = legacy
		} else {
			dir = filepath.Join(home, ".dscli", "chrome-profile")
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("无法创建 Chrome profile 目录: %w", err)
	}
	return dir, nil
}

// NetworkCheck verifies that the target URL's host is reachable via TCP
// before launching a browser. This avoids wasting time on a truly down
// network — Chrome would otherwise report ERR_INTERNET_DISCONNECTED and
// fail after a much longer timeout.
//
// The check connects directly from the host, bypassing Chrome's network
// stack, so it only fails when the host actually has no connectivity.
// On URL parse errors the check is skipped (assume reachable).
func NetworkCheck(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil // can't parse, skip check
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("网络不可达 (%s): %w", host, err)
	}
	_ = conn.Close()
	return nil
}

// chromiumExecAllocatorOptions builds the chromedp ExecAllocator options
// for launching the managed Chrome. Only NewChromium uses it; it is
// extracted so the flag/env wiring stays in one place.
func chromiumExecAllocatorOptions(chromePath, userDataDir string, debuggingPort int) []chromedp.ExecAllocatorOption {
	return []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(chromePath),
		chromedp.UserDataDir(userDataDir),
		// Port zero makes Chrome report navigator.webdriver even in a normal
		// desktop session. Use a fresh explicit loopback port instead. This
		// does not make CDP automation undetectable to websites.
		chromedp.Flag("remote-debugging-port", strconv.Itoa(debuggingPort)),
		chromedp.Flag("remote-debugging-address", "127.0.0.1"),
		// Prevent chromedp from disabling the sandbox automatically as root.
		chromedp.Flag("no-sandbox", false),
		chromedp.Flag("headless", !desktopAvailable()),
		chromedp.Flag("start-minimized", desktopAvailable()),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-session-crashed-bubble", true),
	}
}

// availableDebuggingPort selects an unused local port. Chrome must bind it
// itself, so the reservation is released before launch; a bind conflict fails
// startup rather than falling back to an externally accessible endpoint.
func availableDebuggingPort() (int, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("allocate Chrome debugging port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, fmt.Errorf("release Chrome debugging port: %w", err)
	}
	return port, nil
}

// NewChromium creates a new chromedp ExecAllocator backed by a local
// Chrome/Chromium browser. The caller must call the returned cancel func
// to shut down the browser when done.
//
// Usage:
//
//	ctx, cancel, err := NewChromium(parentCtx)
//	if err != nil { return err }
//	defer cancel()
//	tabCtx, tabCancel := chromedp.NewContext(ctx)
//	defer tabCancel()
func NewChromium(ctx context.Context) (context.Context, func(), error) {
	span, ctx := clog.StartSpanFromContext(ctx, "NewChromium")
	defer span.Finish()
	chromePath, err := findChrome()
	if err != nil {
		return nil, nil, err
	}
	userDataDir, err := chromeUserDataDir()
	if err != nil {
		return nil, nil, err
	}

	port, err := availableDebuggingPort()
	if err != nil {
		return nil, nil, err
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, chromiumExecAllocatorOptions(chromePath, userDataDir, port)...)
	return allocCtx, allocCancel, nil
}
