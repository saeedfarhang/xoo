package bot

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/xooshe/xoo/api/internal/models"
)

const pageSize = 6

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
	default:
		c.send(chatID, "Try /notes, /lists, /today — or /start for the menu.", menuMarkup(c.appURL(userID)))
	}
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
		c.answerCallback(callbackID, "Unknown action")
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
			c.send(chatID, "Note not found.", notesListMarkupLabeled(0, 0, nil, c.appURL(userID)))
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
			c.send(chatID, "List not found.", listsListMarkupLabeled(0, 0, nil, c.appURL(userID)))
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
		c.answerCallback(callbackID, "Item gone")
		return
	}
	next := !it.Done
	_, err = c.store.UpdateItem(userID, it.ChecklistID, itemID, models.ItemInput{Done: &next})
	if err != nil {
		c.answerCallback(callbackID, "Failed")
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
		c.answerCallback(callbackID, "Item gone")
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
		c.answerCallback(callbackID, "Failed")
		return
	}
	c.answerCallback(callbackID, "Marked done")
	c.showChecklist(chatID, userID, it.ChecklistID, messageID, true)
}
