package bot

import (
	"encoding/json"
	"log"
	"strconv"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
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
	return c.sendParams("sendMessage", chatID, 0, text, reminderMarkup(opts.ChecklistID, opts.ItemID, c.webAppURL))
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
		{Command: "help", Description: "What you can do here"},
	}
	cfg := tgbotapi.NewSetMyCommands(cmds...)
	if _, err := c.api.Request(cfg); err != nil {
		log.Printf("bot setMyCommands: %v", err)
	}
}
