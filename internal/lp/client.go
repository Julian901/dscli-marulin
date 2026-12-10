package lp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/chromedp/chromedp"
)

// ChatMessage contains only user-visible content, not reasoning or shell output.
type ChatMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Client owns a lazy browser for the entire terminal conversation.
type Client struct {
	ctx     context.Context
	session *webChatSession
}

func NewClient(ctx context.Context) *Client { return &Client{ctx: ctx, session: newWebChatSession()} }
func (c *Client) Close()                    { c.session.Close() }
func (c *Client) Send(ctx context.Context, text string, opts WebChatOptions) (WebChatResult, error) {
	// The browser's lifetime must not depend on a single interrupted request.
	if _, err := c.session.ensureTab(c.ctx); err != nil {
		return WebChatResult{}, err
	}
	return HandleWebChat(withWebChatSession(ctx, c.session), text, opts)
}
func (c *Client) Resume(ctx context.Context, opts WebChatOptions) (WebChatResult, error) {
	if _, err := c.session.ensureTab(c.ctx); err != nil {
		return WebChatResult{}, err
	}
	return HandleWebChatResume(withWebChatSession(ctx, c.session), opts)
}
func (c *Client) Login() error {
	tab, err := c.session.ensureTab(c.ctx)
	if err != nil {
		return err
	}
	return chromedp.Run(tab, chromedp.Navigate(deepseekChatURL), chromedp.ActionFunc(waitDesktopLogin))
}

func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 90 {
		s = string([]rune(s)[:90]) + "…"
	}
	return s
}
func (c *Client) Remember(url, title, user, answer string) error {
	if ConversationIDFromURL(url) == "" {
		return fmt.Errorf("invalid conversation URL")
	}
	reg, err := loadConversationRegistry()
	if err != nil {
		return err
	}
	reg.register(url)
	id := ConversationIDFromURL(url)
	entry := reg.Sessions[id]
	if tab := c.session.tabCtx; tab != nil {
		var remote string
		_ = chromedp.Run(tab, chromedp.Evaluate(`(() => {const a=[...document.querySelectorAll('a[href]')].find(a=>a.href===location.href);return a?(a.getAttribute('title')||a.innerText||''):''})()`, &remote))
		if remote != "" {
			title = remote
		}
	}
	if title != "" {
		entry.Title = cleanTitle(title)
	}
	if entry.Title == "" {
		entry.Title = cleanTitle(user)
	}
	if user != "" {
		entry.Messages = append(entry.Messages, ChatMessage{"user", user})
	}
	if answer != "" {
		entry.Messages = append(entry.Messages, ChatMessage{"assistant", answer})
	}
	if len(entry.Messages) > 8 {
		entry.Messages = entry.Messages[len(entry.Messages)-8:]
	}
	reg.Sessions[id] = entry
	return reg.save()
}

// Chats includes local records and the user's sidebar titles, with no model sends.
func (c *Client) Chats(ctx context.Context) ([]ConversationInfo, error) {
	_ = ImportPythonChats()
	chats, err := ListConversations()
	if err != nil {
		return nil, err
	}
	// Local chats are immediately usable, even before the browser has started.
	// Sidebar discovery also makes conversations created outside dscli selectable.
	tab, cleanup, err := c.operation(ctx)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return chats, err
	}
	if err = chromedp.Run(tab, chromedp.Navigate(deepseekChatURL), chromedp.ActionFunc(waitForChatTextarea)); err != nil {
		return chats, err
	}
	var remote []struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	err = chromedp.Run(tab, chromedp.Evaluate(`Array.from(document.querySelectorAll('a[href*="/a/chat/s/"]')).map(a=>({url:a.href,title:a.getAttribute('title')||a.innerText||''}))`, &remote))
	if err != nil {
		return chats, nil
	}
	reg, err := loadConversationRegistry()
	if err != nil {
		return nil, err
	}
	for _, remoteChat := range remote {
		id := ConversationIDFromURL(remoteChat.URL)
		if id == "" {
			continue
		}
		entry, exists := reg.Sessions[id]
		if !exists {
			entry = conversationEntry{URL: remoteChat.URL, UpdatedAt: time.Now().Format(time.RFC3339)}
		}
		if remoteChat.Title != "" {
			entry.Title = cleanTitle(remoteChat.Title)
		}
		reg.Sessions[id] = entry
	}
	if err = reg.save(); err != nil {
		return nil, err
	}
	return ListConversations()
}

// Load is read-only. --keep still uses Resume and executes pending shell blocks.
func (c *Client) Load(keep string) (ConversationInfo, error) { return c.LoadContext(c.ctx, keep) }
func (c *Client) LoadContext(request context.Context, keep string) (ConversationInfo, error) {
	_ = ImportPythonChats()
	url, err := resolveConversation(keep)
	if err != nil {
		return ConversationInfo{}, err
	}
	tab, cleanup, err := c.operation(request)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return ConversationInfo{}, err
	}
	if err = chromedp.Run(tab, chromedp.ActionFunc(func(ctx context.Context) error { return openChat(ctx, url) })); err != nil {
		return ConversationInfo{}, err
	}
	var loadedURL string
	if err := chromedp.Run(tab, chromedp.Location(&loadedURL)); err != nil {
		return ConversationInfo{}, err
	}
	if loadedURL != url {
		return ConversationInfo{}, fmt.Errorf("чат недоступен или удалён в DeepSeek")
	}
	reg, err := loadConversationRegistry()
	if err != nil {
		return ConversationInfo{}, err
	}
	id := ConversationIDFromURL(url)
	entry := reg.Sessions[id]
	entry.URL = url
	// Query the site's authenticated sync endpoint from the current browser,
	// using the same upstream mechanism as pending-command recovery.
	var result struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	js := fmt.Sprintf(jsFetchTailFmt, quoteJS(id), 0, 0)
	js = strings.Replace(js, "return {found: true, tail: {", `return {messages: [...msgs].sort((a,b)=>Number(a.message_id)-Number(b.message_id)).slice(-8).map(m=>({role:m.role,content:m.content||''})), found: true, tail: {`, 1)
	_ = chromedp.Run(tab, chromedp.ActionFunc(func(ctx context.Context) error { return evaluateAwait(ctx, js, &result) }))
	var messages []ChatMessage
	for _, m := range result.Messages {
		text := visibleMessage(m.Role, m.Content)
		if text != "" {
			messages = append(messages, ChatMessage{strings.ToLower(m.Role), text})
		}
	}
	if len(messages) > 0 {
		entry.Messages = messages
	}
	reg.register(url)
	entry.UpdatedAt = reg.Sessions[id].UpdatedAt
	reg.Sessions[id] = entry
	_ = reg.save()
	_ = c.Remember(url, entry.Title, "", "")
	return ConversationInfo{ID: id, URL: url, Title: entry.Title, UpdatedAt: entry.UpdatedAt, Messages: entry.Messages}, nil
}
func visibleMessage(role, text string) string {
	text = strings.TrimSpace(turnMarkerRE.ReplaceAllString(text, ""))
	if strings.EqualFold(role, "ASSISTANT") {
		raw := strings.TrimSpace(text)
		raw = strings.TrimPrefix(raw, "```json")
		raw = strings.TrimPrefix(raw, "```")
		raw = strings.TrimSuffix(strings.TrimSpace(raw), "```")
		var envelope struct {
			Final     *string         `json:"final"`
			ToolCalls json.RawMessage `json:"tool_calls"`
		}
		if json.Unmarshal([]byte(raw), &envelope) == nil && (envelope.Final != nil || len(envelope.ToolCalls) > 0) {
			if envelope.Final == nil {
				return ""
			}
			return strings.TrimSpace(*envelope.Final)
		}
	}
	if strings.EqualFold(role, "USER") {
		if i := strings.LastIndex(text, "## User Request\n\n"); i >= 0 {
			text = text[i+len("## User Request\n\n"):]
		}
		if strings.Contains(text, "script") && strings.Contains(text, "exit code:") {
			return ""
		}
		if i := strings.LastIndex(text, "[TASK]"); i >= 0 {
			text = text[i+len("[TASK]"):]
			text = strings.SplitN(text, "\n\nBegin the task", 2)[0]
		}
	}
	if strings.EqualFold(role, "ASSISTANT") && strings.Contains(text, "<shell") {
		return ""
	}
	return strings.TrimSpace(text)
}

// Migrate metadata from the former Python installation, never browser credentials.
func ImportPythonChats() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root := filepath.Join(home, ".config", "dscli", "sessions")
	reg, err := loadConversationRegistry()
	if err != nil {
		return err
	}
	changed := false
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var old struct {
			URL     string     `json:"url"`
			Title   string     `json:"title"`
			Entries [][]string `json:"entries"`
			Updated float64    `json:"updated_at"`
		}
		if json.Unmarshal(data, &old) != nil {
			return nil
		}
		id := ConversationIDFromURL(old.URL)
		if id == "" {
			return nil
		}
		if _, exists := reg.Sessions[id]; exists {
			return nil
		}
		entry := conversationEntry{URL: old.URL, Title: cleanTitle(old.Title), UpdatedAt: time.Unix(int64(old.Updated), 0).Format(time.RFC3339)}
		for _, e := range old.Entries {
			if len(e) != 2 {
				continue
			}
			role := ""
			if e[0] == "task" {
				role = "user"
				if entry.Title == "" {
					entry.Title = cleanTitle(e[1])
				}
			}
			if e[0] == "outcome" {
				role = "assistant"
			}
			if role != "" {
				entry.Messages = append(entry.Messages, ChatMessage{role, e[1]})
			}
		}
		if len(entry.Messages) > 8 {
			entry.Messages = entry.Messages[len(entry.Messages)-8:]
		}
		reg.Sessions[id] = entry
		changed = true
		return nil
	})
	if changed {
		reg.trim()
		return reg.save()
	}
	return nil
}

func (c *Client) CurrentURL() string {
	if c.session.tabCtx == nil {
		return ""
	}
	var url string
	_ = chromedp.Run(c.session.tabCtx, chromedp.Location(&url))
	if ConversationIDFromURL(url) == "" {
		return ""
	}
	return url
}
func (c *Client) Stop() {
	if c.session.tabCtx != nil {
		_ = chromedp.Run(c.session.tabCtx, chromedp.Evaluate(jsStopGeneration, nil))
	}
}

func (c *Client) operation(request context.Context) (context.Context, func(), error) {
	tab, err := c.session.ensureTab(c.ctx)
	if err != nil {
		return nil, nil, err
	}
	if err = chromedp.Run(tab); err != nil {
		return nil, nil, err
	}
	operation, cancel := context.WithCancel(tab)
	stop := context.AfterFunc(request, cancel)
	if sink := eventSink(request); sink != nil {
		operation = WithEvents(operation, sink)
	}
	return operation, func() { stop(); cancel() }, nil
}
