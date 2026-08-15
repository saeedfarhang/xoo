package bot

import (
	"log"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/xooshe/xoo/api/internal/models"
)

// Run polls Telegram updates until the channel closes.
func Run(c *Client) error {
	if c == nil || c.api == nil {
		return nil
	}
	log.Printf("bot authorized as @%s", c.api.Self.UserName)
	c.registerCommands()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := c.api.GetUpdatesChan(u)

	for update := range updates {
		if update.CallbackQuery != nil {
			cq := update.CallbackQuery
			if cq.Message == nil || cq.Message.Chat == nil || !cq.Message.Chat.IsPrivate() {
				c.answerCallback(cq.ID, "Open Biblique in a private chat")
				continue
			}
			userID := cq.From.ID
			if cq.Message.Chat.ID != userID {
				c.answerCallback(cq.ID, "Open Biblique in a private chat")
				continue
			}
			_ = c.store.UpsertUser(models.User{
				TelegramID: userID,
				FirstName:  cq.From.FirstName,
				Username:   cq.From.UserName,
			})
			chatID := userID
			msgID := 0
			if cq.Message != nil {
				chatID = cq.Message.Chat.ID
				msgID = cq.Message.MessageID
			}
			c.handleCallback(chatID, msgID, userID, cq.Data, cq.ID)
			continue
		}
		if update.Message == nil || update.Message.From == nil {
			continue
		}
		if !update.Message.Chat.IsPrivate() {
			continue
		}
		text := strings.TrimSpace(update.Message.Text)
		if text == "" || !strings.HasPrefix(text, "/") {
			continue
		}
		userID := update.Message.From.ID
		_ = c.store.UpsertUser(models.User{
			TelegramID: userID,
			FirstName:  update.Message.From.FirstName,
			Username:   update.Message.From.UserName,
		})
		c.handleCommand(update.Message.Chat.ID, userID, update.Message.From.FirstName, text)
	}
	return nil
}
