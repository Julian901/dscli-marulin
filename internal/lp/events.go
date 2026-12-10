package lp

import (
	"context"
	"fmt"
	"github.com/chromedp/chromedp"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

type Event struct {
	Kind string
	Text string
}
type eventKey struct{}

func WithEvents(ctx context.Context, sink func(Event)) context.Context {
	return context.WithValue(ctx, eventKey{}, sink)
}
func eventSink(ctx context.Context) func(Event) {
	sink, _ := ctx.Value(eventKey{}).(func(Event))
	return sink
}
func emit(ctx context.Context, kind, text string) bool {
	if sink := eventSink(ctx); sink != nil {
		sink(Event{kind, text})
		return true
	}
	return false
}
func notice(ctx context.Context, text string) {
	if !emit(ctx, "status", text) {
		fmt.Fprintln(os.Stderr, text)
	}
}

var diagnostics atomic.Bool

func SetDiagnostics(enabled bool) { diagnostics.Store(enabled) }
func diagnosticf(format string, args ...any) {
	if diagnostics.Load() {
		fmt.Fprintf(os.Stderr, format, args...)
	}
}
func diagnosticln(args ...any) {
	if diagnostics.Load() {
		fmt.Fprintln(os.Stderr, args...)
	}
}

// Read the server's current finished reply without reloading the browser page.
func currentReplySnapshot(ctx context.Context, url, sent string) (string, string, int, bool) {
	id := ConversationIDFromURL(url)
	if id == "" {
		return "", "", 0, false
	}
	js := fmt.Sprintf(jsFetchTailFmt, quoteJS(id), 0, 0)
	js = strings.Replace(js, "return {found: true, tail: {", `return {request: [...msgs].filter(m=>m.role==='USER').sort((a,b)=>Number(b.message_id)-Number(a.message_id))[0]?.content||'', found: true, tail: {`, 1)
	var raw map[string]any
	timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if err := evaluateAwait(timeout, js, &raw); err != nil {
		return "", "", 0, false
	}
	tail, _ := raw["tail"].(map[string]any)
	found, _ := raw["found"].(bool)
	if !found || tail == nil {
		return "", "", 0, false
	}
	request, _ := raw["request"].(string)
	marker := currentTurnMarker(sent)
	if (marker != "" && !strings.Contains(request, marker)) || (marker == "" && strings.TrimSpace(request) != strings.TrimSpace(sent)) {
		return "", "", 0, false
	}
	role, _ := tail["role"].(string)
	status, _ := tail["status"].(string)
	content, _ := tail["content"].(string)
	think, _ := tail["thinking"].(string)
	if role != "ASSISTANT" || status != "FINISHED" || !answerUsable(content) {
		return "", "", 0, false
	}
	return content, think, 0, true
}

const jsLatestReasoning = `(() => {const nodes=document.querySelectorAll('.ds-think-content');const n=nodes[nodes.length-1];return n?(n.innerText||n.textContent||''):''})()`

func collectReasoning(ctx context.Context) string {
	var text string
	if err := chromedp.Evaluate(jsLatestReasoning, &text).Do(ctx); err != nil {
		return ""
	}
	guard, _ := ctx.Value(sessionGuardKey{}).(*sessionGuard)
	if guard == nil || text == "" || text == guard.baselineReasoning {
		return ""
	}
	if text != guard.lastReasoning {
		guard.lastReasoning = text
		emit(ctx, "reasoning", text)
	}
	return text
}

var turnMarkerRE = regexp.MustCompile(`\[dscli_turn:[a-f0-9]+\]`)

func currentTurnMarker(text string) string {
	markers := turnMarkerRE.FindAllString(text, -1)
	if len(markers) == 0 {
		return ""
	}
	return markers[len(markers)-1]
}
