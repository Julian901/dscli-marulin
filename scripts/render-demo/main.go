// Render real CLI widgets with synthetic conversations for README screenshots.
package main

import (
	"context"
	"fmt"
	"github.com/chromedp/chromedp"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	text, err := exec.Command("go", "run", ".", "demo").Output()
	if err != nil {
		panic(err)
	}
	doc := `<html><style>body{margin:0;padding:30px;background:#171c21;color:#cbd5df}pre{margin:0;font:18px/1.45 "DejaVu Sans Mono",monospace;white-space:pre-wrap}</style><pre>` + html.EscapeString(string(text)) + `</pre></html>`
	chrome := os.Getenv("DSCLI_CHROME_PATH")
	if chrome == "" {
		chrome, _ = exec.LookPath("chromium")
	}
	if chrome == "" {
		home, _ := os.UserHomeDir()
		matches, _ := filepath.Glob(filepath.Join(home, ".cache/ms-playwright/chromium-*/chrome-linux64/chrome"))
		if len(matches) > 0 {
			chrome = matches[len(matches)-1]
		}
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome), chromedp.WindowSize(1140, 850))
	alloc, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, closeTab := chromedp.NewContext(alloc)
	defer closeTab()
	ctx, timeout := context.WithTimeout(ctx, 30*time.Second)
	defer timeout()
	var png []byte
	if err = chromedp.Run(ctx, chromedp.Navigate("data:text/html;charset=utf-8,"+url.PathEscape(doc)), chromedp.FullScreenshot(&png, 100)); err != nil {
		panic(err)
	}
	if err = os.WriteFile("docs/terminal.png", png, 0644); err != nil {
		panic(err)
	}
	fmt.Println("docs/terminal.png")
}
