package bot

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/models"
)

func esc(s string) string { return html.EscapeString(s) }

func formatHome(name string) string {
	who := "there"
	if strings.TrimSpace(name) != "" {
		who = esc(name)
	}
	return fmt.Sprintf(
		"<b>Biblique</b>\nHi %s — notes and lists without leaving chat.\n\nPick a section, or open the app to edit.",
		who,
	)
}

func formatHelp() string {
	return strings.TrimSpace(`
<b>Commands</b>
/notes — browse notes
/lists — browse checklists
/today — today’s lists & dues
/reset — reset your backup password
/start — home menu

Tap a checklist item to toggle it. Use <b>Open app</b> when you need the full editor.
`)
}

func formatNotesList(notes []models.Note, page, pageSize int) (string, [][2]string, int) {
	total := len(notes)
	if total == 0 {
		return "<b>Notes</b>\n\nNo notes yet. Open the app to write your first one.", nil, 0
	}
	totalPages := (total + pageSize - 1) / pageSize
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	start := page * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<b>Notes</b> · %d\n", total))
	if totalPages > 1 {
		b.WriteString(fmt.Sprintf("<i>Page %d/%d</i>\n", page+1, totalPages))
	}
	b.WriteString("\n")
	var items [][2]string
	for i := start; i < end; i++ {
		n := notes[i]
		title := n.Title
		if strings.TrimSpace(title) == "" {
			title = "Untitled"
		}
		preview := oneLine(n.Body, 60)
		b.WriteString(fmt.Sprintf("%d. <b>%s</b>\n", i+1, esc(title)))
		if preview != "" {
			b.WriteString(fmt.Sprintf("   <i>%s</i>\n", esc(preview)))
		}
		items = append(items, [2]string{fmt.Sprintf("%d. %s", i+1, title), n.ID})
	}
	return b.String(), items, totalPages
}

func formatNote(n *models.Note) string {
	title := n.Title
	if strings.TrimSpace(title) == "" {
		title = "Untitled"
	}
	body := strings.TrimSpace(n.Body)
	if body == "" {
		body = "(empty)"
	}
	when := n.UpdatedAt.Local().Format("Jan 2 · 15:04")
	return fmt.Sprintf("<b>%s</b>\n<i>Updated %s</i>\n\n%s", esc(title), esc(when), esc(body))
}

func formatListsList(lists []models.Checklist, page, pageSize int) (string, [][2]string, int) {
	grouped := collapseSeries(lists)
	total := len(grouped)
	if total == 0 {
		return "<b>Checklists</b>\n\nNo lists yet. Open the app to create one.", nil, 0
	}
	totalPages := (total + pageSize - 1) / pageSize
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	start := page * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<b>Checklists</b> · %d\n", total))
	if totalPages > 1 {
		b.WriteString(fmt.Sprintf("<i>Page %d/%d</i>\n", page+1, totalPages))
	}
	b.WriteString("\n")
	var items [][2]string
	for i := start; i < end; i++ {
		c := grouped[i]
		done, tot := progress(c)
		badge := ""
		if c.NotifyEnabled {
			badge = " · notify"
		}
		if c.RepeatRule != "" && c.RepeatRule != models.RepeatNone {
			badge += " · " + c.RepeatRule
		}
		line := fmt.Sprintf("%d. <b>%s</b> · %d/%d%s", i+1, esc(c.Title), done, tot, esc(badge))
		b.WriteString(line + "\n")
		label := fmt.Sprintf("%d. %s (%d/%d)", i+1, c.Title, done, tot)
		items = append(items, [2]string{label, c.ID})
	}
	return b.String(), items, totalPages
}

func collapseSeries(lists []models.Checklist) []models.Checklist {
	today := time.Now().UTC().Format("2006-01-02")
	type bucket struct {
		pick  models.Checklist
		score int
	}
	order := make([]string, 0, len(lists))
	byKey := map[string]*bucket{}
	for _, c := range lists {
		key := c.ID
		if c.SeriesID != nil && *c.SeriesID != "" {
			key = *c.SeriesID
		}
		score := 0
		if c.OccurrenceDate != nil {
			if *c.OccurrenceDate == today {
				score = 3
			} else if *c.OccurrenceDate > today {
				score = 2
			} else {
				score = 1
			}
		}
		if existing, ok := byKey[key]; ok {
			if score > existing.score || (score == existing.score && c.OccurrenceDate != nil &&
				(existing.pick.OccurrenceDate == nil || *c.OccurrenceDate < *existing.pick.OccurrenceDate)) {
				existing.pick = c
				existing.score = score
			}
			continue
		}
		order = append(order, key)
		cp := c
		byKey[key] = &bucket{pick: cp, score: score}
	}
	out := make([]models.Checklist, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k].pick)
	}
	return out
}

func formatChecklist(c *models.Checklist) (string, [][2]string) {
	done, tot := progress(*c)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<b>%s</b>\n", esc(c.Title)))
	meta := fmt.Sprintf("%d/%d done", done, tot)
	if c.DueDate != nil {
		meta += " · " + *c.DueDate
	}
	if c.OccurrenceDate != nil && (c.DueDate == nil || *c.OccurrenceDate != *c.DueDate) {
		meta += " · " + *c.OccurrenceDate
	}
	b.WriteString("<i>" + esc(meta) + "</i>\n\n")

	var buttons [][2]string
	if tot == 0 {
		b.WriteString("No items yet.")
		return b.String(), buttons
	}
	const maxToggle = 15
	for i, it := range c.Items {
		mark := "☐"
		if it.Done {
			mark = "☑"
		}
		line := fmt.Sprintf("%s %s", mark, it.Text)
		b.WriteString(esc(line) + "\n")
		if i < maxToggle {
			btnLabel := mark + " " + it.Text
			buttons = append(buttons, [2]string{btnLabel, it.ID})
		}
	}
	if tot > maxToggle {
		b.WriteString(fmt.Sprintf("\n<i>Showing toggles for first %d items. Open app for the rest.</i>", maxToggle))
	} else {
		b.WriteString("\n<i>Tap an item to toggle.</i>")
	}
	return b.String(), buttons
}

func formatToday(lists []models.Checklist) (string, [][2]string) {
	today := time.Now().UTC().Format("2006-01-02")
	var due []models.Checklist
	for _, c := range lists {
		if matchesToday(c, today) {
			due = append(due, c)
		}
	}
	if len(due) == 0 {
		return "<b>Today</b>\n\nNothing due today. Enjoy the calm — or open Lists.", nil
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<b>Today</b> · %s\n\n", esc(today)))
	var items [][2]string
	for i, c := range due {
		done, tot := progress(c)
		b.WriteString(fmt.Sprintf("%d. <b>%s</b> · %d/%d\n", i+1, esc(c.Title), done, tot))
		items = append(items, [2]string{fmt.Sprintf("%d. %s (%d/%d)", i+1, c.Title, done, tot), c.ID})
	}
	return b.String(), items
}

func matchesToday(c models.Checklist, today string) bool {
	if c.OccurrenceDate != nil && *c.OccurrenceDate == today {
		return true
	}
	if c.DueDate != nil && *c.DueDate == today && (c.OccurrenceDate == nil) {
		return true
	}
	return false
}

func progress(c models.Checklist) (done, total int) {
	items := c.Items
	total = len(items)
	for _, it := range items {
		if it.Done {
			done++
		}
	}
	return done, total
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
