package notify

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/bot"
	"github.com/xooshe/xoo/api/internal/db"
	"github.com/xooshe/xoo/api/internal/models"
)

type Sender interface {
	SendReminder(chatID int64, text string, opts bot.ReminderOpts) error
}

// Start runs a reminder loop until the process exits.
func Start(store *db.Store, sender Sender, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	log.Printf("notify worker started (interval=%s)", interval)
	t := time.NewTicker(interval)
	defer t.Stop()
	// Run once immediately
	runOnce(store, sender, interval)
	for range t.C {
		runOnce(store, sender, interval)
	}
}

func runOnce(store *db.Store, sender Sender, interval time.Duration) {
	lists, err := store.ListNotifyCandidates()
	if err != nil {
		log.Printf("notify: list candidates: %v", err)
		return
	}
	now := time.Now().UTC()
	for i := range lists {
		c := &lists[i]
		processChecklist(store, sender, c, now, interval)
	}
}

func processChecklist(store *db.Store, sender Sender, c *models.Checklist, nowUTC time.Time, interval time.Duration) {
	if !c.NotifyEnabled || len(c.NotifyOffsets) == 0 {
		return
	}
	loc := loadLocation(c.NotifyTZ)
	nowLocal := nowUTC.In(loc)

	date := ""
	if c.OccurrenceDate != nil && strings.TrimSpace(*c.OccurrenceDate) != "" {
		date = *c.OccurrenceDate
	} else if c.DueDate != nil {
		date = *c.DueDate
	}
	if date == "" {
		return
	}

	hasItemTimes := false
	for _, item := range c.Items {
		if !item.Done && item.DueTime != nil && strings.TrimSpace(*item.DueTime) != "" {
			hasItemTimes = true
			dueAt, ok := dueInstant(date, item.DueTime, loc)
			if !ok {
				continue
			}
			for _, offset := range c.NotifyOffsets {
				tryFire(store, sender, c, &item.ID, item.Text, offset, dueAt, nowLocal, interval)
			}
		}
	}
	if !hasItemTimes {
		dueAt, ok := dueInstant(date, nil, loc)
		if ok {
			for _, offset := range c.NotifyOffsets {
				tryFire(store, sender, c, nil, "", offset, dueAt, nowLocal, interval)
			}
		}
	}
}

func tryFire(
	store *db.Store,
	sender Sender,
	c *models.Checklist,
	itemID *string,
	itemText string,
	offsetKey string,
	dueAt, nowLocal time.Time,
	interval time.Duration,
) {
	delta, ok := offsetDuration(offsetKey)
	if !ok {
		return
	}
	fireAt := dueAt.Add(-delta)
	// Window: [fireAt, fireAt+interval)
	if nowLocal.Before(fireAt) || !nowLocal.Before(fireAt.Add(interval)) {
		return
	}
	fireDate := dueAt.Format("2006-01-02")
	first, err := store.TryLogNotification(c.UserID, c.ID, itemID, offsetKey, fireDate)
	if err != nil {
		log.Printf("notify: log: %v", err)
		return
	}
	if !first {
		return
	}
	text := buildMessage(c.Title, itemText, offsetKey, dueAt)
	if err := sender.SendReminder(c.UserID, text, bot.ReminderOpts{
		ChecklistID: c.ID,
		ItemID:      itemID,
	}); err != nil {
		log.Printf("notify: send to %d: %v", c.UserID, err)
		store.ClearNotificationLog(c.ID, itemID, offsetKey, fireDate)
	} else {
		log.Printf("notify: sent %s for checklist=%s item=%v", offsetKey, c.ID, itemID)
	}
}

func buildMessage(listTitle, itemText, offsetKey string, dueAt time.Time) string {
	when := dueAt.Format("15:04")
	// HTML for Telegram parse_mode
	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
		return r.Replace(s)
	}
	lt, it := esc(listTitle), esc(itemText)
	switch {
	case itemText != "" && offsetKey == models.NotifyAtDue:
		return fmt.Sprintf("⏰ <b>Reminder</b>\n“%s” in <b>%s</b> is due now (%s).", it, lt, when)
	case itemText != "":
		return fmt.Sprintf("⏰ <b>Reminder</b>\n“%s” in <b>%s</b> is due in %s (%s).", it, lt, humanOffset(offsetKey), when)
	case offsetKey == models.NotifyAtDue:
		return fmt.Sprintf("⏰ <b>Reminder</b>\n<b>%s</b> is due now (%s).", lt, when)
	default:
		return fmt.Sprintf("⏰ <b>Reminder</b>\n<b>%s</b> is due in %s (%s).", lt, humanOffset(offsetKey), when)
	}
}

func humanOffset(key string) string {
	switch key {
	case models.Notify15m:
		return "15 minutes"
	case models.Notify1h:
		return "1 hour"
	case models.Notify1d:
		return "1 day"
	default:
		return key
	}
}

func offsetDuration(key string) (time.Duration, bool) {
	switch key {
	case models.NotifyAtDue:
		return 0, true
	case models.Notify15m:
		return 15 * time.Minute, true
	case models.Notify1h:
		return time.Hour, true
	case models.Notify1d:
		return 24 * time.Hour, true
	default:
		return 0, false
	}
}

func dueInstant(date string, timeStr *string, loc *time.Location) (time.Time, bool) {
	hm := "09:00"
	if timeStr != nil && strings.TrimSpace(*timeStr) != "" {
		hm = strings.TrimSpace(*timeStr)
		if len(hm) >= 5 {
			hm = hm[:5]
		}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+hm, loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func loadLocation(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

// Ensure bot.Client satisfies Sender at compile time.
var _ Sender = (*bot.Client)(nil)
