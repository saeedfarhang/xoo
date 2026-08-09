package bot

import "strings"

type webAppInfo struct {
	URL string `json:"url"`
}

type inlineButton struct {
	Text         string      `json:"text"`
	URL          string      `json:"url,omitempty"`
	CallbackData string      `json:"callback_data,omitempty"`
	WebApp       *webAppInfo `json:"web_app,omitempty"`
}

type inlineMarkup struct {
	InlineKeyboard [][]inlineButton `json:"inline_keyboard"`
}

func btn(text, data string) inlineButton {
	return inlineButton{Text: text, CallbackData: data}
}

func openAppBtn(webAppURL string) *inlineButton {
	if webAppURL == "" {
		return nil
	}
	b := inlineButton{Text: "Open app"}
	if strings.HasPrefix(webAppURL, "https://") {
		b.WebApp = &webAppInfo{URL: webAppURL}
	} else {
		b.URL = webAppURL
	}
	return &b
}

func row(btns ...inlineButton) []inlineButton { return btns }

func markup(rows ...[]inlineButton) *inlineMarkup {
	var out [][]inlineButton
	for _, r := range rows {
		if len(r) > 0 {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &inlineMarkup{InlineKeyboard: out}
}

func withOpenApp(m *inlineMarkup, webAppURL string) *inlineMarkup {
	app := openAppBtn(webAppURL)
	if app == nil {
		return m
	}
	if m == nil {
		return markup(row(*app))
	}
	m.InlineKeyboard = append(m.InlineKeyboard, row(*app))
	return m
}

func menuMarkup(webAppURL string) *inlineMarkup {
	return withOpenApp(
		markup(
			row(btn("Notes", "notes:0"), btn("Lists", "lists:0")),
			row(btn("Today", "today")),
		),
		webAppURL,
	)
}

func notesListMarkupLabeled(page, totalPages int, items [][2]string, webAppURL string) *inlineMarkup {
	var rows [][]inlineButton
	for _, it := range items {
		rows = append(rows, row(btn(truncate(it[0], 48), "note:"+it[1])))
	}
	var nav []inlineButton
	if page > 0 {
		nav = append(nav, btn("← Prev", "notes:"+itoa(page-1)))
	}
	nav = append(nav, btn("Menu", "menu"))
	if page+1 < totalPages {
		nav = append(nav, btn("Next →", "notes:"+itoa(page+1)))
	}
	rows = append(rows, nav)
	return withOpenApp(markup(rows...), webAppURL)
}

func noteViewMarkup(webAppURL string) *inlineMarkup {
	return withOpenApp(
		markup(row(btn("← Notes", "notes:0"), btn("Menu", "menu"))),
		webAppURL,
	)
}

func listsListMarkupLabeled(page, totalPages int, items [][2]string, webAppURL string) *inlineMarkup {
	var rows [][]inlineButton
	for _, it := range items {
		rows = append(rows, row(btn(truncate(it[0], 48), "list:"+it[1])))
	}
	var nav []inlineButton
	if page > 0 {
		nav = append(nav, btn("← Prev", "lists:"+itoa(page-1)))
	}
	nav = append(nav, btn("Menu", "menu"))
	if page+1 < totalPages {
		nav = append(nav, btn("Next →", "lists:"+itoa(page+1)))
	}
	rows = append(rows, nav)
	return withOpenApp(markup(rows...), webAppURL)
}

func checklistViewMarkup(listID string, items [][2]string, webAppURL string) *inlineMarkup {
	var rows [][]inlineButton
	for _, it := range items {
		rows = append(rows, row(btn(truncate(it[0], 56), "tog:"+it[1])))
	}
	rows = append(rows, row(btn("↻ Refresh", "list:"+listID), btn("← Lists", "lists:0")))
	rows = append(rows, row(btn("Menu", "menu")))
	return withOpenApp(markup(rows...), webAppURL)
}

func todayMarkup(items [][2]string, webAppURL string) *inlineMarkup {
	var rows [][]inlineButton
	for _, it := range items {
		rows = append(rows, row(btn(truncate(it[0], 48), "list:"+it[1])))
	}
	rows = append(rows, row(btn("All lists", "lists:0"), btn("Menu", "menu")))
	return withOpenApp(markup(rows...), webAppURL)
}

func reminderMarkup(listID string, itemID *string, webAppURL string) *inlineMarkup {
	var rows [][]inlineButton
	if itemID != nil && *itemID != "" {
		rows = append(rows, row(btn("Mark done", "done:"+*itemID)))
	}
	if listID != "" {
		rows = append(rows, row(btn("Show list", "list:"+listID)))
	}
	rows = append(rows, row(btn("Menu", "menu")))
	return withOpenApp(markup(rows...), webAppURL)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
