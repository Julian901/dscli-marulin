package lp

import (
	"bytes"
	"context"
	"github.com/Julian901/dscli-marulin/internal/outfmt"
	"github.com/Julian901/dscli-marulin/internal/shellblock"
	"os"
	"testing"
	"time"
)

func TestStructuredLoopDoesNotPrintReasoningOrScripts(t *testing.T) {
	oldSend, oldExec := handleWebChatSend, handleWebChatExecShell
	t.Cleanup(func() {
		handleWebChatSend = oldSend
		handleWebChatExecShell = oldExec
		outfmt.SetOutputWriter(os.Stdout)
	})
	var out bytes.Buffer
	outfmt.SetOutputWriter(&out)
	handleWebChatSend = func(context.Context, string, WebChatOptions) (WebChatResult, error) {
		return WebChatResult{Content: shellFinalTest, Reasoning: "second hidden reasoning", URL: "https://chat.deepseek.com/a/chat/s/test"}, nil
	}
	handleWebChatExecShell = func(context.Context, string, string, time.Duration) (*shellblock.RunResult, error) {
		return &shellblock.RunResult{Number: 1, OutputPath: "/tmp/fixture.txt"}, nil
	}
	var events []Event
	ctx := WithEvents(context.Background(), func(e Event) { events = append(events, e) })
	result, err := handleWebChatShellLoop(ctx, WebChatResult{Content: shellBlockTest, Reasoning: "first hidden reasoning", URL: "https://chat.deepseek.com/a/chat/s/test"}, WebChatOptions{Role: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Printed || out.Len() != 0 {
		t.Fatalf("raw transcript leaked: %q", out.String())
	}
	reasoning, status := 0, 0
	for _, e := range events {
		if e.Kind == "reasoning" {
			reasoning++
		}
		if e.Kind == "status" {
			status++
		}
	}
	if reasoning != 2 || status < 1 {
		t.Fatal(events)
	}
}
