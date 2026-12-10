package main

import (
	"bytes"
	"context"
	"github.com/Julian901/dscli-marulin/internal/lp"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChoiceByTitleAndNumber(t *testing.T) {
	chats := []lp.ConversationInfo{{URL: "first", Title: "Портфолио"}, {URL: "second", Title: "Лендинг"}}
	inputs := []string{"bad", "4", "2"}
	var out bytes.Buffer
	selected, err := chooseConversation(chats, func(string) (string, error) { v := inputs[0]; inputs = inputs[1:]; return v, nil }, &out)
	if err != nil || selected != "second" || !strings.Contains(out.String(), "1. Портфолио") {
		t.Fatalf("%q %v %s", selected, err, out.String())
	}
}
func TestChoiceCancelDoesNotLoad(t *testing.T) {
	var out bytes.Buffer
	id, err := chooseConversation([]lp.ConversationInfo{{URL: "never"}}, func(string) (string, error) { return "0", nil }, &out)
	if id != "" || err != nil {
		t.Fatal(id, err)
	}
}
func TestPreviewHumanMessagesAndBoundedLength(t *testing.T) {
	var out bytes.Buffer
	showPreview(&out, lp.ConversationInfo{Title: "Title", Messages: []lp.ChatMessage{{Role: "user", Text: "Request"}, {Role: "assistant", Text: strings.Repeat("x", 900)}}})
	if !strings.Contains(out.String(), "Вы: Request") || !strings.Contains(out.String(), "DeepSeek:") || len(out.String()) > 1200 {
		t.Fatal(out.Len())
	}
}
func TestImageMarkersPreserveOrderAndCancellation(t *testing.T) {
	input := &chatInput{images: map[string]string{"[Image 1]": "one.png", "[Image 2]": "two.png", "[Image 3]": "deleted.png"}}
	text, files := input.attachments("[Image 2] compare [Image 1]")
	if strings.Join(files, ",") != "two.png,one.png" || strings.Contains(text, "Image") {
		t.Fatal(text, files)
	}
}
func TestClipboardImageAndText(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_SESSION_TYPE", "x11")
	old := clipboardCommand
	defer func() { clipboardCommand = old }()
	clipboardCommand = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[len(args)-1] == "TARGETS" {
			return []byte("image/png\nUTF8_STRING"), nil
		}
		return []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)), nil
	}
	paste, err := readClipboard()
	if err != nil || paste.Image == "" {
		t.Fatal(paste, err)
	}
	info, err := os.Stat(paste.Image)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	clipboardCommand = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[len(args)-1] == "TARGETS" {
			return []byte("UTF8_STRING"), nil
		}
		return []byte("Привет\nмир"), nil
	}
	paste, err = readClipboard()
	if err != nil || paste.Text != "Привет\nмир" {
		t.Fatal(paste, err)
	}
}
func TestNoAPIModeOrKeyRequirement(t *testing.T) {
	for _, cmd := range rootCmd.Commands() {
		for _, name := range []string{"models", "balance", "fim", "chat", "file"} {
			if cmd.Name() == name {
				t.Fatalf("API command retained: %s", name)
			}
		}
	}
	if strings.Contains(rootCmd.Long, "DEEPSEEK_API_KEY") {
		t.Fatal("API requirement retained")
	}
}
func TestRootHelpDoesNotLaunchBrowser(t *testing.T) {
	t.Setenv("DSCLI_PROFILE_DIR", filepath.Join(t.TempDir(), "must-not-exist"))
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	t.Cleanup(func() { rootCmd.SetOut(os.Stdout) })
	rootCmd.SetArgs([]string{"--help"})
	defer rootCmd.SetArgs(nil)
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("DSCLI_PROFILE_DIR")); !os.IsNotExist(err) {
		t.Fatal("browser profile created before input")
	}
}

func TestCtrlVBindingCreatesAttachmentMarker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_SESSION_TYPE", "x11")
	old := clipboardCommand
	defer func() { clipboardCommand = old }()
	clipboardCommand = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[len(args)-1] == "TARGETS" {
			return []byte("image/png"), nil
		}
		return []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)), nil
	}
	input := newChatInput()
	line, pos, ok := input.terminal.AutoCompleteCallback("Text ", 5, 22)
	if !ok || line != "Text [Image 1] " || pos != len(line) {
		t.Fatal(line, pos, ok)
	}
	text, files := input.attachments(line)
	if text != "Text" || len(files) != 1 {
		t.Fatal(text, files)
	}
}
