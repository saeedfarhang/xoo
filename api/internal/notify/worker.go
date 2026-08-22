package notify

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/bot"
	"github.com/xooshe/xoo/api/internal/db"
	"github.com/xooshe/xoo/api/internal/models"
)

const catchupWindow = 10 * time.Minute

type Sender interface {
	SendReminder(chatID int64, text string, opts bot.ReminderOpts) error
}

// Start runs a reminder loop until the process exits.
func Start(store *db.Store, sender Sender, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	log.Printf("notify worker started (interval=%s catchup=%s)", interval, catchupWindow)
	t := time.NewTicker(interval)
	defer t.Stop()
	runOnce(store, sender)
	for range t.C {
		runOnce(store, sender)
	}
}

func runOnce(store *db.Store, sender Sender) {
	lists, err := store.ListNotifyCandidates()
	if err != nil {
		log.Printf("notify: list candidates: %v", err)
		return
	}
	if len(lists) == 0 {
		return
	}
	log.Printf("notify: tick candidates=%d", len(lists))
	now := time.Now().UTC()
	for i := range lists {
		processChecklist(store, sender, &lists[i], now)
	}
}

func processChecklist(store *db.Store, sender Sender, c *models.Checklist, nowUTC time.Time) {
	if !c.NotifyEnabled {
		return
	}
	offsets := c.NotifyOffsets
	if len(offsets) == 0 {
		offsets = []string{models.NotifyAtDue}
	}
	loc := loadLocation(c.NotifyTZ)
	nowLocal := nowUTC.In(loc)

	date := checklistDate(c)
	hasItemTimes := false
	for i := range c.Items {
		item := &c.Items[i]
		if item.Done || item.DueTime == nil || strings.TrimSpace(*item.DueTime) == "" {
			continue
		}
		hasItemTimes = true
		itemDate := date
		if item.DueDate != nil && strings.TrimSpace(*item.DueDate) != "" {
			itemDate = strings.TrimSpace(*item.DueDate)
		}
		if itemDate == "" {
			itemDate = nowLocal.Format("2006-01-02")
		}
		dueAt, ok := dueInstant(itemDate, item.DueTime, loc)
		if !ok {
			log.Printf("notify: bad item time checklist=%s item=%s date=%s time=%s tz=%s", c.ID, item.ID, itemDate, *item.DueTime, loc.String())
			continue
		}
		for _, offset := range offsets {
			tryFire(store, sender, c, &item.ID, item.Text, offset, dueAt, nowLocal)
		}
	}
	if hasItemTimes {
		return
	}
	if date == "" {
		return
	}
	dueAt, ok := dueInstant(date, nil, loc)
	if !ok {
		log.Printf("notify: bad list date checklist=%s date=%s", c.ID, date)
		return
	}
	for _, offset := range offsets {
		tryFire(store, sender, c, nil, "", offset, dueAt, nowLocal)
	}
}

func checklistDate(c *models.Checklist) string {
	if c.OccurrenceDate != nil && strings.TrimSpace(*c.OccurrenceDate) != "" {
		return strings.TrimSpace(*c.OccurrenceDate)
	}
	if c.DueDate != nil {
		return strings.TrimSpace(*c.DueDate)
	}
	return ""
}

func inFireWindow(fireAt, nowLocal time.Time, window time.Duration) bool {
	if nowLocal.Before(fireAt) {
		return false
	}
	return nowLocal.Sub(fireAt) < window
}

func tryFire(
	store *db.Store,
	sender Sender,
	c *models.Checklist,
	itemID *string,
	itemText string,
	offsetKey string,
	dueAt, nowLocal time.Time,
) {
	delta, ok := offsetDuration(offsetKey)
	if !ok {
		return
	}
	fireAt := dueAt.Add(-delta)
	if !inFireWindow(fireAt, nowLocal, catchupWindow) {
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
		log.Printf("notify: send to %d checklist=%s: %v (open the bot with /start once)", c.UserID, c.ID, err)
		store.ClearNotificationLog(c.ID, itemID, offsetKey, fireDate)
	} else {
		log.Printf("notify: sent %s checklist=%s item=%v fire_at=%s tz=%s", offsetKey, c.ID, itemID, fireAt.Format(time.RFC3339), locName(c.NotifyTZ))
	}
}

func locName(tz string) string {
	if strings.TrimSpace(tz) == "" {
		return "UTC"
	}
	return strings.TrimSpace(tz)
}

func buildMessage(listTitle, itemText, offsetKey string, dueAt time.Time) string {
	when := dueAt.Format("15:04")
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
	case models.Notify1h:
		return "1 hour"
	case models.Notify1d:
		return "1 day"
	}
	if n, ok := parseMinuteOffset(key); ok {
		if n == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", n)
	}
	return key
}

func offsetDuration(key string) (time.Duration, bool) {
	switch key {
	case models.NotifyAtDue:
		return 0, true
	case models.Notify1h:
		return time.Hour, true
	case models.Notify1d:
		return 24 * time.Hour, true
	}
	if n, ok := parseMinuteOffset(key); ok {
		return time.Duration(n) * time.Minute, true
	}
	return 0, false
}

func parseMinuteOffset(key string) (int, bool) {
	if !strings.HasSuffix(key, "m") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(key, "m"))
	if err != nil || n <= 0 || n > 24*60 {
		return 0, false
	}
	return n, true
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
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		log.Printf("notify: unknown tz %q (install tzdata); using UTC", tz)
		return time.UTC
	}
	return loc
}

var _ Sender = (*bot.Client)(nil)
