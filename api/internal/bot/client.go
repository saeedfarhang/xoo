package bot

import (
	"encoding/json"
	"log"
	"net/url"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/xooshe/xoo/api/internal/auth"
	"github.com/xooshe/xoo/api/internal/db"
)

type Config struct {
	Token     string
	WebAppURL string
	Store     *db.Store
}

// Client sends messages and handles updates.
type Client struct {
	api       *tgbotapi.BotAPI
	webAppURL string
	store     *db.Store
}

func NewClient(token, webAppURL string, store *db.Store) (*Client, error) {
	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, err
	}
	return &Client{api: api, webAppURL: webAppURL, store: store}, nil
}

func (c *Client) Username() string {
	if c == nil || c.api == nil {
		return ""
	}
	return c.api.Self.UserName
}

func (c *Client) telegramUser(userID int64) *auth.TelegramUser {
	u := &auth.TelegramUser{ID: userID}
	if rec, err := c.store.GetUser(userID); err == nil && rec != nil {
		u.FirstName = rec.FirstName
		u.Username = rec.Username
	}
	return u
}

func (c *Client) appURL(userID int64) string {
	base := strings.TrimSpace(c.webAppURL)
	if base == "" || userID == 0 {
		return base
	}
	tok, err := auth.IssueLinkToken(c.telegramUser(userID), 0)
	if err != nil {
		log.Printf("bot link token: %v", err)
		return base
	}
	full := appendAuthQuery(base, tok)
	if parsed, err := url.Parse(full); err == nil {
		q := parsed.Query()
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k)
		}
		log.Printf("bot open-app user=%d scheme=%s host=%s path=%s query_keys=%v tg_auth_len=%d tg_auth_prefix=%s",
			userID, parsed.Scheme, parsed.Host, parsed.Path, keys, len(tok), auth.Redact(tok, 8))
	} else {
		log.Printf("bot open-app user=%d url_len=%d tg_auth_len=%d", userID, len(full), len(tok))
	}
	return full
}

func appendAuthQuery(base, token string) string {
	u, err := url.Parse(base)
	if err != nil {
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		return base + sep + "tg_auth=" + url.QueryEscape(token)
	}
	q := u.Query()
	q.Set("tg_auth", token)
	u.RawQuery = q.Encode()
	return u.String()
}

func (c *Client) setMenuButton(userID int64) {
	if c == nil || c.api == nil || userID == 0 {
		return
	}
	app := c.appURL(userID)
	if !strings.HasPrefix(app, "https://") {
		return
	}
	params := tgbotapi.Params{}
	params["chat_id"] = strconv.FormatInt(userID, 10)
	raw, err := json.Marshal(map[string]any{
		"type":    "web_app",
		"text":    "Open",
		"web_app": map[string]string{"url": app},
	})
	if err != nil {
		return
	}
	params["menu_button"] = string(raw)
	if _, err := c.api.MakeRequest("setChatMenuButton", params); err != nil {
		log.Printf("bot setChatMenuButton: %v", err)
	}
}

type ReminderOpts struct {
	ChecklistID string
	ItemID      *string
}

func (c *Client) sendParams(method string, chatID int64, messageID int, text string, m *inlineMarkup) error {
	params := tgbotapi.Params{}
	params["chat_id"] = strconv.FormatInt(chatID, 10)
	params["text"] = text
	params["parse_mode"] = "HTML"
	params["disable_web_page_preview"] = "true"
	if messageID > 0 {
		params["message_id"] = strconv.Itoa(messageID)
	}
	if m != nil {
		raw, err := json.Marshal(m)
		if err != nil {
			return err
		}
		params["reply_markup"] = string(raw)
	}
	_, err := c.api.MakeRequest(method, params)
	return err
}

// SendReminder DMs the user with quick actions.
func (c *Client) SendReminder(chatID int64, text string, opts ReminderOpts) error {
	if c == nil || c.api == nil {
		return nil
	}
	return c.sendParams("sendMessage", chatID, 0, text, reminderMarkup(opts.ChecklistID, opts.ItemID, c.appURL(chatID)))
}

func (c *Client) send(chatID int64, text string, m *inlineMarkup) {
	if err := c.sendParams("sendMessage", chatID, 0, text, m); err != nil {
		log.Printf("bot send: %v", err)
	}
}

func (c *Client) edit(chatID int64, messageID int, text string, m *inlineMarkup) {
	if err := c.sendParams("editMessageText", chatID, messageID, text, m); err != nil {
		c.send(chatID, text, m)
	}
}

func (c *Client) answerCallback(id, text string) {
	cb := tgbotapi.NewCallback(id, text)
	if _, err := c.api.Request(cb); err != nil {
		log.Printf("bot answerCallback: %v", err)
	}
}

func (c *Client) registerCommands() {
	cmds := []tgbotapi.BotCommand{
		{Command: "start", Description: "Home menu"},
		{Command: "notes", Description: "Browse your notes"},
		{Command: "lists", Description: "Browse checklists"},
		{Command: "today", Description: "Today’s lists & dues"},
		{Command: "reset", Description: "Reset backup password"},
		{Command: "help", Description: "What you can do here"},
	}
	cfg := tgbotapi.NewSetMyCommands(cmds...)
	if _, err := c.api.Request(cfg); err != nil {
		log.Printf("bot setMyCommands: %v", err)
	}
}
