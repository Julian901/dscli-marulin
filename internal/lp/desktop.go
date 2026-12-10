package lp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/systeminfo"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

const jsHumanCheck = `(() => {
 const visible = n => {if(!n)return false;const r=n.getBoundingClientRect(),s=getComputedStyle(n);return r.width>0&&r.height>0&&s.visibility!=='hidden'&&s.display!=='none'&&s.opacity!=='0';};
 if ([...document.querySelectorAll('#cf-overlay,iframe[src*="hcaptcha.com"],iframe[src*="challenges.cloudflare.com"]')].some(visible)) return true;
 return [...document.querySelectorAll('p,div,span')].some(n => visible(n) && /^Please verify you(?:’|')?re human to continue\.?$|^Please verify you are human to continue\.?$/i.test((n.innerText||'').trim()));
})()`

func desktopAvailable() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

func setBrowserVisible(ctx context.Context, visible bool) error {
	state := browser.WindowStateMinimized
	if visible {
		state = browser.WindowStateNormal
	}
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, _, err := browser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		return browser.SetWindowBounds(id, &browser.Bounds{WindowState: state}).Do(ctx)
	}))
	if !visible && os.Getenv("DISPLAY") != "" {
		minimizeX11(ctx)
	}
	if visible {
		_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			return target.ActivateTarget(chromedp.FromContext(ctx).Target.TargetID).Do(ctx)
		}))
	}
	return err
}

func minimizeX11(ctx context.Context) {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return
	}
	c := chromedp.FromContext(ctx)
	if c == nil || c.Browser == nil {
		return
	}
	processes, err := systeminfo.GetProcessInfo().Do(cdp.WithExecutor(ctx, c.Browser))
	if err != nil {
		return
	}
	for _, p := range processes {
		if p.Type != "browser" {
			continue
		}
		timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
		ids, err := exec.CommandContext(timeout, "xdotool", "search", "--pid", fmt.Sprint(p.ID)).Output()
		cancel()
		if err != nil {
			return
		}
		for _, id := range strings.Fields(string(ids)) {
			timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
			_ = exec.CommandContext(timeout, "xdotool", "windowminimize", id).Run()
			cancel()
		}
	}
}

// Wait for manual verification in the SAME tab, without resend or navigation.
// Time spent here does not consume the response poll budget.
func waitHumanCheck(ctx context.Context) (bool, error) {
	var challenge bool
	if err := chromedp.Evaluate(jsHumanCheck, &challenge).Do(ctx); err != nil {
		return false, ctx.Err() // tolerate transient navigation/execution-context errors
	}
	if !challenge {
		return false, nil
	}
	if !desktopAvailable() {
		return true, fmt.Errorf("CAPTCHA requires a desktop browser; reopen dscli in your desktop session")
	}
	_ = setBrowserVisible(ctx, true)
	notice(ctx, "CAPTCHA: пройдите проверку в браузере. Ожидаю…")
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-deadline.C:
			return true, fmt.Errorf("CAPTCHA was not completed within 10 minutes")
		case <-time.After(500 * time.Millisecond):
		}
		if err := chromedp.Evaluate(jsHumanCheck, &challenge).Do(ctx); err == nil && !challenge {
			_ = setBrowserVisible(ctx, false)
			emit(ctx, "status", "Проверка пройдена. Продолжаю…")
			return true, nil
		}
	}
}

func waitDesktopLogin(ctx context.Context) error {
	if !desktopAvailable() {
		return ErrLoginRequired
	}
	_ = setBrowserVisible(ctx, true)
	notice(ctx, "Вход в DeepSeek истёк. Войдите в открывшемся браузере — текущий диалог сохранён.")
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		var state string
		if err := chromedp.Evaluate(jsChatReadyState, &state).Do(ctx); err == nil && state == "ok" {
			if _, err := waitHumanCheck(ctx); err != nil {
				return err
			}
			_ = setBrowserVisible(ctx, false)
			emit(ctx, "status", "Вход восстановлен. Продолжаю…")
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("login timed out")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Preserve the intended chat across a login redirect, without creating a new one.
func openChat(ctx context.Context, url string) error {
	var current string
	if err := chromedp.Location(&current).Do(ctx); err != nil {
		return err
	}
	if current != url {
		if err := chromedp.Navigate(url).Do(ctx); err != nil {
			return err
		}
	}
	if err := waitForChatTextarea(ctx); err != nil {
		return err
	}
	if ConversationIDFromURL(url) != "" {
		if err := chromedp.Location(&current).Do(ctx); err != nil {
			return err
		}
		if current != url {
			if err := chromedp.Navigate(url).Do(ctx); err != nil {
				return err
			}
			if err := waitForChatTextarea(ctx); err != nil {
				return err
			}
			if err := chromedp.Location(&current).Do(ctx); err != nil {
				return err
			}
			if current != url {
				return fmt.Errorf("сохранённый чат недоступен или удалён")
			}
		}
	}
	return nil
}

type sessionGuardKey struct{}
type sessionGuard struct{ resumeURL, baselineReasoning, lastReasoning string }

func withSessionGuard(ctx context.Context, url string) context.Context {
	return context.WithValue(ctx, sessionGuardKey{}, &sessionGuard{resumeURL: url})
}

// Checked before extracting any text as an assistant reply, not after a timeout.
func ensureSession(ctx context.Context) error {
	var state, url string
	if err := chromedp.Evaluate(jsChatReadyState, &state).Do(ctx); err != nil {
		return ctx.Err()
	}
	_ = chromedp.Location(&url).Do(ctx)
	guard, _ := ctx.Value(sessionGuardKey{}).(*sessionGuard)
	if guard != nil && ConversationIDFromURL(url) != "" {
		guard.resumeURL = url
	}
	if state == "login" {
		if err := waitDesktopLogin(ctx); err != nil {
			return err
		}
		if guard != nil && guard.resumeURL != "" {
			if err := openChat(ctx, guard.resumeURL); err != nil {
				return err
			}
		}
	}
	_, err := waitHumanCheck(ctx)
	return err
}
