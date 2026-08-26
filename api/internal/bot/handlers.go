package bot

import (
	"database/sql"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/auth"
	"github.com/xooshe/xoo/api/internal/models"
)

const pageSize = 6

var resetCmdLimiter = auth.NewSimpleLimiter(15*time.Minute, 4)

func (c *Client) handleCommand(chatID int64, userID int64, firstName, text string) {
	cmd := strings.Fields(text)[0]
	cmd = strings.Split(cmd, "@")[0]
	c.setMenuButton(userID)
	switch cmd {
	case "/start", "/menu":
		_ = c.store.UpsertUser(models.User{
			TelegramID: userID,
			FirstName:  firstName,
		})
		c.send(chatID, formatHome(firstName), menuMarkup(c.appURL(userID)))
	case "/help":
		c.send(chatID, formatHelp(), menuMarkup(c.appURL(userID)))
	case "/notes":
		c.showNotes(chatID, userID, 0, 0, false)
	case "/lists":
		c.showLists(chatID, userID, 0, 0, false)
	case "/today":
		c.showToday(chatID, userID, 0, false)
	case "/reset":
		c.handleReset(chatID, userID)
	default:
		c.send(chatID, "Try /notes, /lists, /today, /reset — or /start for the menu.", menuMarkup(c.appURL(userID)))
	}
}

func (c *Client) handleReset(chatID, userID int64) {
	key := "rstbot:" + strconv.FormatInt(userID, 10)
	if !resetCmdLimiter.Allow(key) {
		c.send(chatID, "Too many reset requests. Wait a few minutes, then try again.", menuMarkup(c.appURL(userID)))
		return
	}
	u, err := c.store.GetUser(userID)
	if err != nil || u == nil || !u.HasPassword {
		c.send(chatID, "You don’t have a backup password yet. Open the app and set one in Account.", menuMarkup(c.appURL(userID)))
		return
	}
	code, err := auth.GenerateResetCode()
	if err != nil {
		log.Printf("bot reset code: %v", err)
		c.send(chatID, "Couldn’t start a reset. Try again in a moment.", menuMarkup(c.appURL(userID)))
		return
	}
	hash, err := auth.HashResetCode(userID, code)
	if err != nil {
		log.Printf("bot reset hash: %v", err)
		c.send(chatID, "Couldn’t start a reset. Try again in a moment.", menuMarkup(c.appURL(userID)))
		return
	}
	if err := c.store.PutPasswordReset(userID, hash, auth.ResetExpiresAt()); err != nil {
		log.Printf("bot reset store: %v", err)
		c.send(chatID, "Couldn’t start a reset. Try again in a moment.", menuMarkup(c.appURL(userID)))
		return
	}
	c.send(chatID, auth.ResetTelegramHTML(code), menuMarkup(c.appURL(userID)))
}

func (c *Client) handleCallback(chatID int64, messageID int, userID int64, data, callbackID string) {
	data = strings.TrimSpace(data)
	switch {
	case data == "menu":
		c.answerCallback(callbackID, "")
		c.edit(chatID, messageID, formatHome(""), menuMarkup(c.appURL(userID)))
	case data == "today":
		c.answerCallback(callbackID, "Today")
		c.showToday(chatID, userID, messageID, true)
	case strings.HasPrefix(data, "notes:"):
		page, _ := strconv.Atoi(strings.TrimPrefix(data, "notes:"))
		c.answerCallback(callbackID, "")
		c.showNotes(chatID, userID, page, messageID, true)
	case strings.HasPrefix(data, "note:"):
		id := strings.TrimPrefix(data, "note:")
		c.answerCallback(callbackID, "")
		c.showNote(chatID, userID, id, messageID, true)
	case strings.HasPrefix(data, "lists:"):
		page, _ := strconv.Atoi(strings.TrimPrefix(data, "lists:"))
		c.answerCallback(callbackID, "")
		c.showLists(chatID, userID, page, messageID, true)
	case strings.HasPrefix(data, "list:"):
		id := strings.TrimPrefix(data, "list:")
		c.answerCallback(callbackID, "")
		c.showChecklist(chatID, userID, id, messageID, true)
	case strings.HasPrefix(data, "tog:"):
		itemID := strings.TrimPrefix(data, "tog:")
		c.toggleItem(chatID, userID, itemID, messageID, callbackID)
	case strings.HasPrefix(data, "done:"):
		itemID := strings.TrimPrefix(data, "done:")
		c.markDone(chatID, userID, itemID, messageID, callbackID)
	default:
		c.answerCallback(callbackID, "That isn’t available.")
	}
}

func (c *Client) showNotes(chatID, userID int64, page, messageID int, edit bool) {
	notes, err := c.store.ListNotes(userID)
	if err != nil {
		c.send(chatID, "Couldn’t load notes.", menuMarkup(c.appURL(userID)))
		return
	}
	text, items, totalPages := formatNotesList(notes, page, pageSize)
	m := notesListMarkupLabeled(page, totalPages, items, c.appURL(userID))
	if edit && messageID > 0 {
		c.edit(chatID, messageID, text, m)
		return
	}
	c.send(chatID, text, m)
}

func (c *Client) showNote(chatID, userID int64, id string, messageID int, edit bool) {
	n, err := c.store.GetNote(userID, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.send(chatID, "This note isn’t here anymore.", notesListMarkupLabeled(0, 0, nil, c.appURL(userID)))
			return
		}
		c.send(chatID, "Couldn’t load note.", menuMarkup(c.appURL(userID)))
		return
	}
	text := formatNote(n)
	m := noteViewMarkup(c.appURL(userID))
	if edit && messageID > 0 {
		c.edit(chatID, messageID, text, m)
		return
	}
	c.send(chatID, text, m)
}

func (c *Client) showLists(chatID, userID int64, page, messageID int, edit bool) {
	lists, err := c.store.ListChecklists(userID)
	if err != nil {
		c.send(chatID, "Couldn’t load lists.", menuMarkup(c.appURL(userID)))
		return
	}
	text, items, totalPages := formatListsList(lists, page, pageSize)
	m := listsListMarkupLabeled(page, totalPages, items, c.appURL(userID))
	if edit && messageID > 0 {
		c.edit(chatID, messageID, text, m)
		return
	}
	c.send(chatID, text, m)
}

func (c *Client) showChecklist(chatID, userID int64, id string, messageID int, edit bool) {
	list, err := c.store.GetChecklist(userID, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.send(chatID, "This list isn’t here anymore.", listsListMarkupLabeled(0, 0, nil, c.appURL(userID)))
			return
		}
		c.send(chatID, "Couldn’t load list.", menuMarkup(c.appURL(userID)))
		return
	}
	text, items := formatChecklist(list)
	m := checklistViewMarkup(list.ID, items, c.appURL(userID))
	if edit && messageID > 0 {
		c.edit(chatID, messageID, text, m)
		return
	}
	c.send(chatID, text, m)
}

func (c *Client) showToday(chatID, userID int64, messageID int, edit bool) {
	lists, err := c.store.ListChecklists(userID)
	if err != nil {
		c.send(chatID, "Couldn’t load today.", menuMarkup(c.appURL(userID)))
		return
	}
	text, items := formatToday(lists)
	m := todayMarkup(items, c.appURL(userID))
	if edit && messageID > 0 {
		c.edit(chatID, messageID, text, m)
		return
	}
	c.send(chatID, text, m)
}

func (c *Client) toggleItem(chatID, userID int64, itemID string, messageID int, callbackID string) {
	it, err := c.store.GetItemByID(userID, itemID)
	if err != nil {
		c.answerCallback(callbackID, "That item isn’t here anymore.")
		return
	}
	next := !it.Done
	_, err = c.store.UpdateItem(userID, it.ChecklistID, itemID, models.ItemInput{Done: &next})
	if err != nil {
		c.answerCallback(callbackID, "Couldn’t update that item.")
		return
	}
	if next {
		c.answerCallback(callbackID, "Done")
	} else {
		c.answerCallback(callbackID, "Reopened")
	}
	c.showChecklist(chatID, userID, it.ChecklistID, messageID, true)
}

func (c *Client) markDone(chatID, userID int64, itemID string, messageID int, callbackID string) {
	it, err := c.store.GetItemByID(userID, itemID)
	if err != nil {
		c.answerCallback(callbackID, "That item isn’t here anymore.")
		return
	}
	if it.Done {
		c.answerCallback(callbackID, "Already done")
		c.showChecklist(chatID, userID, it.ChecklistID, messageID, true)
		return
	}
	done := true
	_, err = c.store.UpdateItem(userID, it.ChecklistID, itemID, models.ItemInput{Done: &done})
	if err != nil {
		c.answerCallback(callbackID, "Couldn’t update that item.")
		return
	}
	c.answerCallback(callbackID, "Marked done")
	c.showChecklist(chatID, userID, it.ChecklistID, messageID, true)
}
