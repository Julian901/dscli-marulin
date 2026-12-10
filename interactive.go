package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode"

	"github.com/Julian901/dscli-marulin/internal/lp"
	"github.com/Julian901/dscli-marulin/internal/outfmt"
	"github.com/Julian901/dscli-marulin/internal/version"
	"golang.org/x/term"
)

const mascot = `       /\       /\
      /  \_____/  \
     /   o     o   \
     \      v      /
      \  .----.   /
       /|     |\
      (_|_____|_)
        /     \`

func banner(w io.Writer) {
	fmt.Fprintf(w, "\n%s\n\ndscli · Marulin %s\nWebchat only · без API-ключа\n/resume — чаты · /resume last — последний · Ctrl+V — изображение\n/new — новый чат · /exit или Ctrl+D — выход\n\n", mascot, version.Version)
}
func signalContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, syscall.SIGTERM)
}
func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

type terminalIO struct{}

func (terminalIO) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (terminalIO) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

type chatInput struct {
	terminal *term.Terminal
	images   map[string]string
	counter  int
}

func newChatInput() *chatInput {
	in := &chatInput{images: map[string]string{}}
	in.terminal = term.NewTerminal(terminalIO{}, "❯ ")
	in.terminal.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		if key != 22 {
			return "", 0, false
		}
		paste, err := readClipboard()
		if err != nil {
			fmt.Fprintln(in.terminal, err)
			return line, pos, true
		}
		text := paste.Text
		if paste.Image != "" {
			in.counter++
			marker := fmt.Sprintf("[Image %d]", in.counter)
			in.images[marker] = paste.Image
			text = marker + " "
		}
		return line[:pos] + text + line[pos:], pos + len(text), true
	}
	return in
}
func (in *chatInput) read(prompt string) (string, error) {
	state, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return "", err
	}
	defer term.Restore(int(os.Stdin.Fd()), state)
	in.terminal.SetPrompt(prompt)
	if width, height, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		_ = in.terminal.SetSize(width, height)
	}
	in.terminal.SetBracketedPasteMode(true)
	defer in.terminal.SetBracketedPasteMode(false)
	text, err := in.terminal.ReadLine()
	if errors.Is(err, term.ErrPasteIndicator) {
		err = nil
	}
	return text, err
}
func (in *chatInput) attachments(text string) (string, []string) {
	type marked struct {
		marker, path string
		position     int
	}
	var images []marked
	for marker, path := range in.images {
		if pos := strings.Index(text, marker); pos >= 0 {
			images = append(images, marked{marker, path, pos})
		}
	}
	sort.Slice(images, func(i, j int) bool { return images[i].position < images[j].position })
	var paths []string
	for _, image := range images {
		text = strings.ReplaceAll(text, image.marker, "")
		paths = append(paths, image.path)
	}
	text = strings.TrimSpace(text)
	if text == "" && len(paths) > 0 {
		text = "Посмотри прикреплённое изображение."
	}
	return text, paths
}
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
func showPreview(w io.Writer, chat lp.ConversationInfo) {
	title := chat.Title
	if title == "" {
		title = chat.ID
	}
	fmt.Fprintln(w, "\nОткрыт:", safeText(title))
	messages := chat.Messages
	if len(messages) > 4 {
		messages = messages[len(messages)-4:]
	}
	if len(messages) == 0 {
		fmt.Fprintln(w, "Предпросмотр недоступен; диалог открыт.")
	}
	for _, m := range messages {
		role := "Вы"
		if m.Role == "assistant" {
			role = "DeepSeek"
		}
		runes := []rune(m.Text)
		if len(runes) > 600 {
			runes = append(runes[:600], '…')
		}
		fmt.Fprintf(w, "%s: %s\n", role, safeText(string(runes)))
	}
	fmt.Fprintln(w, "\nНапишите сообщение, чтобы продолжить.")
}
func chooseConversation(chats []lp.ConversationInfo, ask func(string) (string, error), w io.Writer) (string, error) {
	if len(chats) == 0 {
		fmt.Fprintln(w, "Нет сохранённых чатов.")
		return "", nil
	}
	if len(chats) > 20 {
		chats = chats[:20]
	}
	fmt.Fprintln(w, "Последние чаты:")
	for i, chat := range chats {
		title := chat.Title
		if title == "" {
			title = chat.ID
		}
		fmt.Fprintf(w, "%d. %s\n", i+1, safeText(title))
	}
	for {
		input, err := ask("Номер чата (0 — отмена): ")
		if err != nil {
			return "", err
		}
		input = strings.TrimSpace(input)
		if input == "0" || input == "" {
			return "", nil
		}
		n, err := strconv.Atoi(input)
		if err == nil && n >= 1 && n <= len(chats) {
			return chats[n-1].URL, nil
		}
		fmt.Fprintf(w, "Введите число от 1 до %d или 0.\n", len(chats))
	}
}
func interactive(ctx context.Context) error {
	if !isTerminal(os.Stdin) {
		return fmt.Errorf("для интерактивного чата нужен терминал; используйте dscli webchat \"сообщение\"")
	}
	banner(os.Stdout)
	input := newChatInput()
	client := lp.NewClient(ctx)
	defer client.Close()
	outfmt.SetOutputWriter(os.Stdout)
	keep := ""
	for {
		raw, err := input.read("❯ ")
		if errors.Is(err, io.EOF) {
			fmt.Println()
			return nil
		}
		if err != nil {
			return err
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		switch {
		case raw == "/exit" || raw == "/quit":
			return nil
		case raw == "/help":
			fmt.Println("/resume — выбрать чат; /resume last — последний\n/new — новый чат; /exit — выход\nCtrl+V — изображение или текст; Enter — отправить\nwebchat --keep=last возобновляет незавершённые команды.")
			continue
		case raw == "/new":
			keep = ""
			fmt.Println("Новый чат. Напишите сообщение.")
			continue
		case raw == "/resume" || raw == "/resume last":
			selected := "last"
			if raw == "/resume" {
				chats, err := client.Chats(ctx)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					continue
				}
				selected, err = chooseConversation(chats, input.read, os.Stdout)
				if err != nil || selected == "" {
					continue
				}
			}
			chat, err := client.Load(selected)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			keep = chat.URL
			showPreview(os.Stdout, chat)
			continue
		case strings.HasPrefix(raw, "/"):
			fmt.Println("Неизвестная команда. /help — список команд.")
			continue
		}
		text, images := input.attachments(raw)
		request, cancel := signal.NotifyContext(ctx, os.Interrupt)
		result, err := client.Send(request, text, lp.WebChatOptions{Keep: keep, Role: "dev", Attachments: images})
		cancel()
		if err != nil {
			client.Stop()
			if url := client.CurrentURL(); url != "" {
				keep = url
				_ = client.Remember(keep, "", text, "")
			}
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
			continue
		}
		if result.URL != "" {
			keep = result.URL
			_ = client.Remember(keep, "", text, result.Content)
		}
		if !result.Printed {
			fmt.Println(result.Content)
		}
	}
}
func loginBrowser(ctx context.Context) error {
	client := lp.NewClient(ctx)
	defer client.Close()
	return client.Login()
}
