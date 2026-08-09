package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xooshe/xoo/api/internal/models"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	if _, err := d.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = d.Close()
		return nil, err
	}
	s := &Store{db: d}
	if err := s.migrate(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
  telegram_id INTEGER PRIMARY KEY,
  username TEXT NOT NULL DEFAULT '',
  first_name TEXT NOT NULL DEFAULT '',
  last_seen TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS notes (
  id TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY(user_id) REFERENCES users(telegram_id)
);
CREATE TABLE IF NOT EXISTS checklists (
  id TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  due_date TEXT,
  due_time TEXT,
  series_id TEXT,
  template_id TEXT,
  occurrence_date TEXT,
  repeat_rule TEXT NOT NULL DEFAULT 'none',
  repeat_weekdays TEXT,
  repeat_horizon INTEGER NOT NULL DEFAULT 14,
  notify_enabled INTEGER NOT NULL DEFAULT 0,
  notify_offsets TEXT,
  notify_tz TEXT NOT NULL DEFAULT 'UTC',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY(user_id) REFERENCES users(telegram_id)
);
CREATE TABLE IF NOT EXISTS checklist_items (
  id TEXT PRIMARY KEY,
  checklist_id TEXT NOT NULL,
  text TEXT NOT NULL DEFAULT '',
  done INTEGER NOT NULL DEFAULT 0,
  position INTEGER NOT NULL DEFAULT 0,
  due_date TEXT,
  due_time TEXT,
  template_item_key TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY(checklist_id) REFERENCES checklists(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS notification_log (
  id TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL,
  checklist_id TEXT NOT NULL,
  item_id TEXT,
  offset_key TEXT NOT NULL,
  fire_date TEXT NOT NULL,
  sent_at TEXT NOT NULL,
  UNIQUE (checklist_id, item_id, offset_key, fire_date)
);
CREATE INDEX IF NOT EXISTS idx_notes_user ON notes(user_id);
CREATE INDEX IF NOT EXISTS idx_checklists_user ON checklists(user_id);
CREATE INDEX IF NOT EXISTS idx_items_checklist ON checklist_items(checklist_id);
PRAGMA foreign_keys = ON;
`)
	if err != nil {
		return err
	}
	// Add new columns on existing DBs before indexes that reference them.
	return s.ensureColumns()
}

func (s *Store) ensureColumns() error {
	checklistCols := []struct {
		name string
		ddl  string
	}{
		{"due_date", "ALTER TABLE checklists ADD COLUMN due_date TEXT"},
		{"due_time", "ALTER TABLE checklists ADD COLUMN due_time TEXT"},
		{"series_id", "ALTER TABLE checklists ADD COLUMN series_id TEXT"},
		{"template_id", "ALTER TABLE checklists ADD COLUMN template_id TEXT"},
		{"occurrence_date", "ALTER TABLE checklists ADD COLUMN occurrence_date TEXT"},
		{"repeat_rule", "ALTER TABLE checklists ADD COLUMN repeat_rule TEXT NOT NULL DEFAULT 'none'"},
		{"repeat_weekdays", "ALTER TABLE checklists ADD COLUMN repeat_weekdays TEXT"},
		{"repeat_horizon", "ALTER TABLE checklists ADD COLUMN repeat_horizon INTEGER NOT NULL DEFAULT 14"},
		{"notify_enabled", "ALTER TABLE checklists ADD COLUMN notify_enabled INTEGER NOT NULL DEFAULT 0"},
		{"notify_offsets", "ALTER TABLE checklists ADD COLUMN notify_offsets TEXT"},
		{"notify_tz", "ALTER TABLE checklists ADD COLUMN notify_tz TEXT NOT NULL DEFAULT 'UTC'"},
	}
	for _, c := range checklistCols {
		if !s.hasColumn("checklists", c.name) {
			if _, err := s.db.Exec(c.ddl); err != nil {
				return err
			}
		}
	}
	itemCols := []struct {
		name string
		ddl  string
	}{
		{"due_date", "ALTER TABLE checklist_items ADD COLUMN due_date TEXT"},
		{"due_time", "ALTER TABLE checklist_items ADD COLUMN due_time TEXT"},
		{"template_item_key", "ALTER TABLE checklist_items ADD COLUMN template_item_key TEXT"},
	}
	for _, c := range itemCols {
		if !s.hasColumn("checklist_items", c.name) {
			if _, err := s.db.Exec(c.ddl); err != nil {
				return err
			}
		}
	}
	_, _ = s.db.Exec(`
CREATE TABLE IF NOT EXISTS notification_log (
  id TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL,
  checklist_id TEXT NOT NULL,
  item_id TEXT,
  offset_key TEXT NOT NULL,
  fire_date TEXT NOT NULL,
  sent_at TEXT NOT NULL,
  UNIQUE (checklist_id, item_id, offset_key, fire_date)
)`)
	_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_checklists_series ON checklists(series_id)`)
	_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_checklists_occurrence ON checklists(user_id, occurrence_date)`)
	_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_checklists_notify ON checklists(notify_enabled)`)
	return nil
}

func (s *Store) hasColumn(table, col string) bool {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false
		}
		if name == col {
			return true
		}
	}
	return false
}

func now() time.Time {
	return time.Now().UTC()
}

func fmtTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(v string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		t, _ = time.Parse(time.RFC3339, v)
	}
	return t
}

func todayDate() string {
	return time.Now().UTC().Format("2006-01-02")
}

func parseDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, time.UTC)
}

func nullStr(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}

func scanNullStr(ns sql.NullString) *string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	v := ns.String
	return &v
}

func encodeWeekdays(days []int) any {
	if len(days) == 0 {
		return nil
	}
	b, err := json.Marshal(days)
	if err != nil {
		return nil
	}
	return string(b)
}

func decodeWeekdays(ns sql.NullString) []int {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	var days []int
	if err := json.Unmarshal([]byte(ns.String), &days); err != nil {
		return nil
	}
	return days
}

func encodeOffsets(offsets []string) any {
	norm := normalizeOffsets(offsets)
	if len(norm) == 0 {
		return nil
	}
	b, err := json.Marshal(norm)
	if err != nil {
		return nil
	}
	return string(b)
}

func decodeOffsets(ns sql.NullString) []string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	var offsets []string
	if err := json.Unmarshal([]byte(ns.String), &offsets); err != nil {
		return nil
	}
	return normalizeOffsets(offsets)
}

func normalizeOffsets(offsets []string) []string {
	allowed := map[string]bool{
		models.NotifyAtDue: true,
		models.Notify15m:   true,
		models.Notify1h:    true,
		models.Notify1d:    true,
	}
	seen := map[string]bool{}
	var out []string
	for _, o := range offsets {
		o = strings.TrimSpace(o)
		if !allowed[o] || seen[o] {
			continue
		}
		seen[o] = true
		out = append(out, o)
	}
	return out
}

func normalizeRepeatRule(rule string) string {
	switch rule {
	case models.RepeatDaily, models.RepeatWeekly, models.RepeatWeekdays:
		return rule
	default:
		return models.RepeatNone
	}
}

func normalizeDate(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	if _, err := parseDate(v); err != nil {
		return nil
	}
	return &v
}

func normalizeTime(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	// Accept HH:MM or HH:MM:SS → store HH:MM
	if len(v) >= 5 && v[2] == ':' {
		v = v[:5]
		h := v[:2]
		m := v[3:5]
		if h >= "00" && h <= "23" && m >= "00" && m <= "59" {
			return &v
		}
	}
	return nil
}

func strPtr(s string) *string { return &s }

func (s *Store) UpsertUser(u models.User) error {
	u.LastSeen = now()
	_, err := s.db.Exec(`
INSERT INTO users (telegram_id, username, first_name, last_seen)
VALUES (?, ?, ?, ?)
ON CONFLICT(telegram_id) DO UPDATE SET
  username=excluded.username,
  first_name=excluded.first_name,
  last_seen=excluded.last_seen
`, u.TelegramID, u.Username, u.FirstName, fmtTime(u.LastSeen))
	return err
}

func (s *Store) GetUser(id int64) (*models.User, error) {
	row := s.db.QueryRow(`SELECT telegram_id, username, first_name, last_seen FROM users WHERE telegram_id=?`, id)
	var u models.User
	var lastSeen string
	if err := row.Scan(&u.TelegramID, &u.Username, &u.FirstName, &lastSeen); err != nil {
		return nil, err
	}
	u.LastSeen = parseTime(lastSeen)
	return &u, nil
}

func (s *Store) ListNotes(userID int64) ([]models.Note, error) {
	rows, err := s.db.Query(`
SELECT id, user_id, title, body, created_at, updated_at
FROM notes WHERE user_id=? ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Note
	for rows.Next() {
		var n models.Note
		var cAt, uAt string
		if err := rows.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &cAt, &uAt); err != nil {
			return nil, err
		}
		n.CreatedAt = parseTime(cAt)
		n.UpdatedAt = parseTime(uAt)
		out = append(out, n)
	}
	if out == nil {
		out = []models.Note{}
	}
	return out, rows.Err()
}

func (s *Store) GetNote(userID int64, id string) (*models.Note, error) {
	row := s.db.QueryRow(`
SELECT id, user_id, title, body, created_at, updated_at
FROM notes WHERE id=? AND user_id=?`, id, userID)
	var n models.Note
	var cAt, uAt string
	if err := row.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &cAt, &uAt); err != nil {
		return nil, err
	}
	n.CreatedAt = parseTime(cAt)
	n.UpdatedAt = parseTime(uAt)
	return &n, nil
}

func (s *Store) CreateNote(userID int64, title, body string) (*models.Note, error) {
	t := now()
	n := &models.Note{
		ID:        uuid.NewString(),
		UserID:    userID,
		Title:     title,
		Body:      body,
		CreatedAt: t,
		UpdatedAt: t,
	}
	_, err := s.db.Exec(`
INSERT INTO notes (id, user_id, title, body, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`, n.ID, n.UserID, n.Title, n.Body, fmtTime(n.CreatedAt), fmtTime(n.UpdatedAt))
	if err != nil {
		return nil, err
	}
	return n, nil
}

func (s *Store) UpdateNote(userID int64, id, title, body string) (*models.Note, error) {
	n, err := s.GetNote(userID, id)
	if err != nil {
		return nil, err
	}
	n.Title = title
	n.Body = body
	n.UpdatedAt = now()
	_, err = s.db.Exec(`UPDATE notes SET title=?, body=?, updated_at=? WHERE id=? AND user_id=?`,
		n.Title, n.Body, fmtTime(n.UpdatedAt), id, userID)
	if err != nil {
		return nil, err
	}
	return n, nil
}

func (s *Store) DeleteNote(userID int64, id string) error {
	res, err := s.db.Exec(`DELETE FROM notes WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return sql.ErrNoRows
	}
	return nil
}

const checklistSelect = `
SELECT id, user_id, title, due_date, due_time, series_id, template_id, occurrence_date,
       repeat_rule, repeat_weekdays, repeat_horizon,
       notify_enabled, notify_offsets, notify_tz,
       created_at, updated_at
FROM checklists`

func (s *Store) scanChecklist(row interface {
	Scan(dest ...any) error
}) (*models.Checklist, error) {
	var c models.Checklist
	var dueDate, dueTime, seriesID, templateID, occDate, weekdays, offsets, tz sql.NullString
	var cAt, uAt string
	var horizon, notifyEnabled sql.NullInt64
	var rule sql.NullString
	if err := row.Scan(
		&c.ID, &c.UserID, &c.Title,
		&dueDate, &dueTime, &seriesID, &templateID, &occDate,
		&rule, &weekdays, &horizon,
		&notifyEnabled, &offsets, &tz,
		&cAt, &uAt,
	); err != nil {
		return nil, err
	}
	c.DueDate = scanNullStr(dueDate)
	c.DueTime = scanNullStr(dueTime)
	c.SeriesID = scanNullStr(seriesID)
	c.TemplateID = scanNullStr(templateID)
	c.OccurrenceDate = scanNullStr(occDate)
	c.RepeatRule = models.RepeatNone
	if rule.Valid && rule.String != "" {
		c.RepeatRule = normalizeRepeatRule(rule.String)
	}
	c.RepeatWeekdays = decodeWeekdays(weekdays)
	c.RepeatHorizon = 14
	if horizon.Valid && horizon.Int64 > 0 {
		c.RepeatHorizon = int(horizon.Int64)
	}
	c.NotifyEnabled = notifyEnabled.Valid && notifyEnabled.Int64 != 0
	c.NotifyOffsets = decodeOffsets(offsets)
	c.NotifyTZ = "UTC"
	if tz.Valid && strings.TrimSpace(tz.String) != "" {
		c.NotifyTZ = strings.TrimSpace(tz.String)
	}
	c.CreatedAt = parseTime(cAt)
	c.UpdatedAt = parseTime(uAt)
	return &c, nil
}

func (s *Store) ListChecklists(userID int64) ([]models.Checklist, error) {
	_ = s.EnsureAllSeries(userID)
	rows, err := s.db.Query(checklistSelect+` WHERE user_id=? ORDER BY
  CASE WHEN occurrence_date IS NULL THEN 1 ELSE 0 END,
  occurrence_date DESC,
  updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	var out []models.Checklist
	for rows.Next() {
		c, err := s.scanChecklist(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for i := range out {
		items, err := s.listItems(out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
	}
	if out == nil {
		out = []models.Checklist{}
	}
	return out, nil
}

func (s *Store) GetChecklist(userID int64, id string) (*models.Checklist, error) {
	row := s.db.QueryRow(checklistSelect+` WHERE id=? AND user_id=?`, id, userID)
	c, err := s.scanChecklist(row)
	if err != nil {
		return nil, err
	}
	if c.SeriesID != nil {
		_ = s.MaterializeSeries(userID, *c.SeriesID)
	}
	items, err := s.listItems(c.ID)
	if err != nil {
		return nil, err
	}
	c.Items = items
	return c, nil
}

func (s *Store) CreateChecklist(userID int64, in models.ChecklistInput) (*models.Checklist, error) {
	t := now()
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Checklist"
	}
	dueDate := normalizeDate(in.DueDate)
	dueTime := normalizeTime(in.DueTime)
	rule := models.RepeatNone
	if in.RepeatRule != nil {
		rule = normalizeRepeatRule(*in.RepeatRule)
	}
	weekdays := []int{}
	if in.RepeatWeekdays != nil {
		weekdays = normalizeWeekdays(*in.RepeatWeekdays)
	}
	horizon := 14
	if in.RepeatHorizon != nil && *in.RepeatHorizon > 0 {
		horizon = *in.RepeatHorizon
	}

	id := uuid.NewString()
	// occurrence_date anchors the series; due_date stays optional (only if user set it)
	occ := dueDate
	if occ == nil && rule != models.RepeatNone {
		today := todayDate()
		occ = &today
	}

	var seriesID, templateID *string
	if rule != models.RepeatNone {
		seriesID = &id
		templateID = &id
		if rule == models.RepeatWeekly && len(weekdays) == 0 && occ != nil {
			if d, err := parseDate(*occ); err == nil {
				weekdays = []int{int(d.Weekday())}
			}
		}
		if rule == models.RepeatWeekdays && len(weekdays) == 0 {
			rule = models.RepeatNone
			seriesID = nil
			templateID = nil
		}
	}

	notifyEnabled := false
	if in.NotifyEnabled != nil {
		notifyEnabled = *in.NotifyEnabled
	}
	var offsets []string
	if in.NotifyOffsets != nil {
		offsets = normalizeOffsets(*in.NotifyOffsets)
	}
	if notifyEnabled && len(offsets) == 0 {
		offsets = []string{models.NotifyAtDue}
	}
	if !notifyEnabled {
		offsets = nil
	}
	tz := "UTC"
	if in.NotifyTZ != nil && strings.TrimSpace(*in.NotifyTZ) != "" {
		tz = strings.TrimSpace(*in.NotifyTZ)
	}

	c := &models.Checklist{
		ID:             id,
		UserID:         userID,
		Title:          title,
		DueDate:        dueDate,
		DueTime:        dueTime,
		SeriesID:       seriesID,
		TemplateID:     templateID,
		OccurrenceDate: occ,
		RepeatRule:     rule,
		RepeatWeekdays: weekdays,
		RepeatHorizon:  horizon,
		NotifyEnabled:  notifyEnabled,
		NotifyOffsets:  offsets,
		NotifyTZ:       tz,
		Items:          []models.ChecklistItem{},
		CreatedAt:      t,
		UpdatedAt:      t,
	}

	ne := 0
	if c.NotifyEnabled {
		ne = 1
	}
	_, err := s.db.Exec(`
INSERT INTO checklists (
  id, user_id, title, due_date, due_time, series_id, template_id, occurrence_date,
  repeat_rule, repeat_weekdays, repeat_horizon,
  notify_enabled, notify_offsets, notify_tz,
  created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.UserID, c.Title, nullStr(c.DueDate), nullStr(c.DueTime),
		nullStr(c.SeriesID), nullStr(c.TemplateID), nullStr(c.OccurrenceDate),
		c.RepeatRule, encodeWeekdays(c.RepeatWeekdays), c.RepeatHorizon,
		ne, encodeOffsets(c.NotifyOffsets), c.NotifyTZ,
		fmtTime(c.CreatedAt), fmtTime(c.UpdatedAt),
	)
	if err != nil {
		return nil, err
	}
	if c.SeriesID != nil {
		if err := s.MaterializeSeries(userID, *c.SeriesID); err != nil {
			return nil, err
		}
		return s.GetChecklist(userID, c.ID)
	}
	return c, nil
}

func normalizeWeekdays(days []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, d := range days {
		if d < 0 || d > 6 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func (s *Store) UpdateChecklist(userID int64, id string, in models.ChecklistInput) (*models.Checklist, error) {
	c, err := s.GetChecklist(userID, id)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(in.Title) != "" {
		c.Title = strings.TrimSpace(in.Title)
	}
	if in.ClearDueDate {
		c.DueDate = nil
	} else if in.DueDate != nil {
		c.DueDate = normalizeDate(in.DueDate)
	}
	if in.ClearDueTime {
		c.DueTime = nil
	} else if in.DueTime != nil {
		c.DueTime = normalizeTime(in.DueTime)
	}
	if in.RepeatHorizon != nil && *in.RepeatHorizon > 0 {
		c.RepeatHorizon = *in.RepeatHorizon
	}
	if in.RepeatWeekdays != nil {
		c.RepeatWeekdays = normalizeWeekdays(*in.RepeatWeekdays)
	}
	if in.NotifyEnabled != nil {
		c.NotifyEnabled = *in.NotifyEnabled
	}
	if in.NotifyOffsets != nil {
		c.NotifyOffsets = normalizeOffsets(*in.NotifyOffsets)
	}
	if in.NotifyTZ != nil && strings.TrimSpace(*in.NotifyTZ) != "" {
		c.NotifyTZ = strings.TrimSpace(*in.NotifyTZ)
	}
	if c.NotifyEnabled && len(c.NotifyOffsets) == 0 {
		c.NotifyOffsets = []string{models.NotifyAtDue}
	}
	if !c.NotifyEnabled {
		c.NotifyOffsets = nil
	}

	prevRule := c.RepeatRule
	if in.RepeatRule != nil {
		c.RepeatRule = normalizeRepeatRule(*in.RepeatRule)
	}

	// Promote to series if enabling repeat
	if c.RepeatRule != models.RepeatNone && c.SeriesID == nil {
		sid := c.ID
		c.SeriesID = &sid
		c.TemplateID = &sid
		if c.OccurrenceDate == nil {
			if c.DueDate != nil {
				c.OccurrenceDate = c.DueDate
			} else {
				today := todayDate()
				c.OccurrenceDate = &today
			}
		}
	}
	if c.RepeatRule == models.RepeatWeekly && len(c.RepeatWeekdays) == 0 && c.OccurrenceDate != nil {
		if d, err := parseDate(*c.OccurrenceDate); err == nil {
			c.RepeatWeekdays = []int{int(d.Weekday())}
		}
	}
	if c.RepeatRule == models.RepeatNone {
		// Keep existing series linkage for past copies; just stop creating new ones from this edit.
		// Still update this occurrence's metadata.
	}

	c.UpdatedAt = now()
	ne := 0
	if c.NotifyEnabled {
		ne = 1
	}
	_, err = s.db.Exec(`
UPDATE checklists SET
  title=?, due_date=?, due_time=?, series_id=?, template_id=?, occurrence_date=?,
  repeat_rule=?, repeat_weekdays=?, repeat_horizon=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=?
WHERE id=? AND user_id=?`,
		c.Title, nullStr(c.DueDate), nullStr(c.DueTime),
		nullStr(c.SeriesID), nullStr(c.TemplateID), nullStr(c.OccurrenceDate),
		c.RepeatRule, encodeWeekdays(c.RepeatWeekdays), c.RepeatHorizon,
		ne, encodeOffsets(c.NotifyOffsets), c.NotifyTZ,
		fmtTime(c.UpdatedAt), id, userID,
	)
	if err != nil {
		return nil, err
	}

	// Forward-sync structure to later occurrences
	if c.SeriesID != nil {
		if err := s.forwardSyncChecklistMeta(userID, c); err != nil {
			return nil, err
		}
		// Materialize if repeat is active (enabled or still active)
		if c.RepeatRule != models.RepeatNone || prevRule != models.RepeatNone {
			// Use series root's rule: update all series members' repeat_rule to match editor's rule when editing
			if err := s.propagateRepeatRule(userID, *c.SeriesID, c); err != nil {
				return nil, err
			}
			if err := s.MaterializeSeries(userID, *c.SeriesID); err != nil {
				return nil, err
			}
		}
	}

	return s.GetChecklist(userID, id)
}

func (s *Store) propagateRepeatRule(userID int64, seriesID string, source *models.Checklist) error {
	ne := 0
	if source.NotifyEnabled {
		ne = 1
	}
	_, err := s.db.Exec(`
UPDATE checklists SET
  repeat_rule=?, repeat_weekdays=?, repeat_horizon=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  template_id=COALESCE(template_id, ?)
WHERE series_id=? AND user_id=?`,
		source.RepeatRule, encodeWeekdays(source.RepeatWeekdays), source.RepeatHorizon,
		ne, encodeOffsets(source.NotifyOffsets), source.NotifyTZ,
		nullStr(source.TemplateID), seriesID, userID,
	)
	return err
}

func (s *Store) forwardSyncChecklistMeta(userID int64, source *models.Checklist) error {
	if source.SeriesID == nil || source.OccurrenceDate == nil {
		return nil
	}
	rows, err := s.db.Query(`
SELECT id FROM checklists
WHERE series_id=? AND user_id=? AND occurrence_date > ? AND id != ?`,
		*source.SeriesID, userID, *source.OccurrenceDate, source.ID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	ne := 0
	if source.NotifyEnabled {
		ne = 1
	}
	for _, id := range ids {
		// Keep each occurrence's occurrence_date and due_date as its own day; sync title + due_time + notify
		_, err := s.db.Exec(`
UPDATE checklists SET title=?, due_time=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=? WHERE id=? AND user_id=?`,
			source.Title, nullStr(source.DueTime),
			ne, encodeOffsets(source.NotifyOffsets), source.NotifyTZ,
			fmtTime(now()), id, userID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteChecklist(userID int64, id string) error {
	n, err := s.DeleteChecklists(userID, []string{id})
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteChecklists removes many checklists owned by the user. Returns how many were deleted.
func (s *Store) DeleteChecklists(userID int64, ids []string) (int, error) {
	seen := map[string]bool{}
	var unique []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return 0, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	deleted := 0
	for _, id := range unique {
		if _, err := tx.Exec(`DELETE FROM checklist_items WHERE checklist_id=?`, id); err != nil {
			return 0, err
		}
		res, err := tx.Exec(`DELETE FROM checklists WHERE id=? AND user_id=?`, id, userID)
		if err != nil {
			return 0, err
		}
		aff, _ := res.RowsAffected()
		deleted += int(aff)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

// GetItemByID loads an item and verifies it belongs to the user.
func (s *Store) GetItemByID(userID int64, itemID string) (*models.ChecklistItem, error) {
	row := s.db.QueryRow(`
SELECT i.id, i.checklist_id, i.text, i.done, i.position, i.due_date, i.due_time, i.template_item_key, i.created_at, i.updated_at
FROM checklist_items i
JOIN checklists c ON c.id = i.checklist_id
WHERE i.id=? AND c.user_id=?`, itemID, userID)
	var it models.ChecklistItem
	var done int
	var dueDate, dueTime, key sql.NullString
	var cAtS, uAtS string
	if err := row.Scan(
		&it.ID, &it.ChecklistID, &it.Text, &done, &it.Position,
		&dueDate, &dueTime, &key, &cAtS, &uAtS,
	); err != nil {
		return nil, err
	}
	it.Done = done == 1
	it.DueDate = scanNullStr(dueDate)
	it.DueTime = scanNullStr(dueTime)
	it.TemplateItemKey = scanNullStr(key)
	it.CreatedAt = parseTime(cAtS)
	it.UpdatedAt = parseTime(uAtS)
	return &it, nil
}

func (s *Store) listItems(checklistID string) ([]models.ChecklistItem, error) {
	rows, err := s.db.Query(`
SELECT id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
FROM checklist_items WHERE checklist_id=? ORDER BY position ASC, created_at ASC`, checklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ChecklistItem
	for rows.Next() {
		var it models.ChecklistItem
		var done int
		var dueDate, dueTime, key sql.NullString
		var cAtS, uAtS string
		if err := rows.Scan(
			&it.ID, &it.ChecklistID, &it.Text, &done, &it.Position,
			&dueDate, &dueTime, &key, &cAtS, &uAtS,
		); err != nil {
			return nil, err
		}
		it.Done = done == 1
		it.DueDate = scanNullStr(dueDate)
		it.DueTime = scanNullStr(dueTime)
		it.TemplateItemKey = scanNullStr(key)
		it.CreatedAt = parseTime(cAtS)
		it.UpdatedAt = parseTime(uAtS)
		out = append(out, it)
	}
	if out == nil {
		out = []models.ChecklistItem{}
	}
	return out, rows.Err()
}

func (s *Store) AddItem(userID int64, checklistID string, in models.ItemInput) (*models.ChecklistItem, error) {
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return nil, err
	}
	text := ""
	if in.Text != nil {
		text = strings.TrimSpace(*in.Text)
	}
	if text == "" {
		return nil, fmt.Errorf("text required")
	}
	var maxPos sql.NullInt64
	_ = s.db.QueryRow(`SELECT MAX(position) FROM checklist_items WHERE checklist_id=?`, checklistID).Scan(&maxPos)
	pos := 0
	if maxPos.Valid {
		pos = int(maxPos.Int64) + 1
	}
	t := now()
	key := uuid.NewString()
	dueDate := normalizeDate(in.DueDate)
	dueTime := normalizeTime(in.DueTime)
	it := &models.ChecklistItem{
		ID:              uuid.NewString(),
		ChecklistID:     checklistID,
		Text:            text,
		Done:            false,
		Position:        pos,
		DueDate:         dueDate,
		DueTime:         dueTime,
		TemplateItemKey: &key,
		CreatedAt:       t,
		UpdatedAt:       t,
	}
	_, err = s.db.Exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
) VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.ChecklistID, it.Text, it.Position,
		nullStr(it.DueDate), nullStr(it.DueTime), nullStr(it.TemplateItemKey),
		fmtTime(it.CreatedAt), fmtTime(it.UpdatedAt),
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(t), checklistID)

	if parent.SeriesID != nil && parent.OccurrenceDate != nil {
		if err := s.forwardAddItem(userID, parent, it); err != nil {
			return nil, err
		}
	}
	return it, nil
}

func (s *Store) forwardAddItem(userID int64, parent *models.Checklist, src *models.ChecklistItem) error {
	rows, err := s.db.Query(`
SELECT id, occurrence_date FROM checklists
WHERE series_id=? AND user_id=? AND occurrence_date > ? AND id != ?`,
		*parent.SeriesID, userID, *parent.OccurrenceDate, parent.ID)
	if err != nil {
		return err
	}
	type later struct {
		id  string
		occ string
	}
	var list []later
	for rows.Next() {
		var l later
		var occ sql.NullString
		if err := rows.Scan(&l.id, &occ); err != nil {
			rows.Close()
			return err
		}
		if occ.Valid {
			l.occ = occ.String
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	t := now()
	for _, l := range list {
		itemDue := src.DueDate
		if itemDue != nil && l.occ != "" {
			itemDue = &l.occ
		}
		_, err := s.db.Exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
) VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), l.id, src.Text, src.Position,
			nullStr(itemDue), nullStr(src.DueTime), nullStr(src.TemplateItemKey),
			fmtTime(t), fmtTime(t),
		)
		if err != nil {
			return err
		}
		_, _ = s.db.Exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(t), l.id)
	}
	return nil
}

func (s *Store) UpdateItem(userID int64, checklistID, itemID string, in models.ItemInput) (*models.ChecklistItem, error) {
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return nil, err
	}
	row := s.db.QueryRow(`
SELECT id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
FROM checklist_items WHERE id=? AND checklist_id=?`, itemID, checklistID)
	var it models.ChecklistItem
	var doneInt int
	var dueDate, dueTime, key sql.NullString
	var cAt, uAt string
	if err := row.Scan(
		&it.ID, &it.ChecklistID, &it.Text, &doneInt, &it.Position,
		&dueDate, &dueTime, &key, &cAt, &uAt,
	); err != nil {
		return nil, err
	}
	it.Done = doneInt == 1
	it.DueDate = scanNullStr(dueDate)
	it.DueTime = scanNullStr(dueTime)
	it.TemplateItemKey = scanNullStr(key)
	it.CreatedAt = parseTime(cAt)

	structureChanged := false
	if in.Text != nil {
		it.Text = strings.TrimSpace(*in.Text)
		structureChanged = true
	}
	if in.Done != nil {
		it.Done = *in.Done
	}
	if in.ClearDueDate {
		it.DueDate = nil
		structureChanged = true
	} else if in.DueDate != nil {
		it.DueDate = normalizeDate(in.DueDate)
		structureChanged = true
	}
	if in.ClearDueTime {
		it.DueTime = nil
		structureChanged = true
	} else if in.DueTime != nil {
		it.DueTime = normalizeTime(in.DueTime)
		structureChanged = true
	}
	if it.TemplateItemKey == nil {
		k := uuid.NewString()
		it.TemplateItemKey = &k
		structureChanged = true
	}

	it.UpdatedAt = now()
	di := 0
	if it.Done {
		di = 1
	}
	_, err = s.db.Exec(`
UPDATE checklist_items SET text=?, done=?, due_date=?, due_time=?, template_item_key=?, updated_at=?
WHERE id=? AND checklist_id=?`,
		it.Text, di, nullStr(it.DueDate), nullStr(it.DueTime), nullStr(it.TemplateItemKey),
		fmtTime(it.UpdatedAt), itemID, checklistID,
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(it.UpdatedAt), checklistID)

	if structureChanged && parent.SeriesID != nil && parent.OccurrenceDate != nil && it.TemplateItemKey != nil {
		if err := s.forwardUpdateItem(userID, parent, &it); err != nil {
			return nil, err
		}
	}
	return &it, nil
}

func (s *Store) forwardUpdateItem(userID int64, parent *models.Checklist, src *models.ChecklistItem) error {
	rows, err := s.db.Query(`
SELECT c.id, c.occurrence_date, i.id
FROM checklists c
JOIN checklist_items i ON i.checklist_id = c.id AND i.template_item_key = ?
WHERE c.series_id=? AND c.user_id=? AND c.occurrence_date > ? AND c.id != ?`,
		*src.TemplateItemKey, *parent.SeriesID, userID, *parent.OccurrenceDate, parent.ID)
	if err != nil {
		return err
	}
	type target struct {
		checklistID string
		itemID      string
		occ         string
	}
	var targets []target
	for rows.Next() {
		var t target
		var occ sql.NullString
		if err := rows.Scan(&t.checklistID, &occ, &t.itemID); err != nil {
			rows.Close()
			return err
		}
		if occ.Valid {
			t.occ = occ.String
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	nowTS := now()
	for _, t := range targets {
		itemDue := src.DueDate
		if itemDue != nil && t.occ != "" {
			itemDue = &t.occ
		}
		_, err := s.db.Exec(`
UPDATE checklist_items SET text=?, position=?, due_date=?, due_time=?, updated_at=?
WHERE id=? AND checklist_id=?`,
			src.Text, src.Position, nullStr(itemDue), nullStr(src.DueTime), fmtTime(nowTS), t.itemID, t.checklistID,
		)
		if err != nil {
			return err
		}
		_, _ = s.db.Exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(nowTS), t.checklistID)
	}
	return nil
}

func (s *Store) DeleteItem(userID int64, checklistID, itemID string) error {
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return err
	}
	var key sql.NullString
	err = s.db.QueryRow(
		`SELECT template_item_key FROM checklist_items WHERE id=? AND checklist_id=?`,
		itemID, checklistID,
	).Scan(&key)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`DELETE FROM checklist_items WHERE id=? AND checklist_id=?`, itemID, checklistID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return sql.ErrNoRows
	}
	_, _ = s.db.Exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(now()), checklistID)

	if key.Valid && key.String != "" && parent.SeriesID != nil && parent.OccurrenceDate != nil {
		_, err = s.db.Exec(`
DELETE FROM checklist_items WHERE template_item_key=? AND checklist_id IN (
  SELECT id FROM checklists
  WHERE series_id=? AND user_id=? AND occurrence_date > ? AND id != ?
)`, key.String, *parent.SeriesID, userID, *parent.OccurrenceDate, parent.ID)
		if err != nil {
			return err
		}
	}
	return nil
}

// EnsureAllSeries materializes every repeating series for a user (lazy on list).
func (s *Store) EnsureAllSeries(userID int64) error {
	rows, err := s.db.Query(`
SELECT DISTINCT series_id FROM checklists
WHERE user_id=? AND series_id IS NOT NULL AND repeat_rule != 'none'`, userID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var sid sql.NullString
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return err
		}
		if sid.Valid {
			ids = append(ids, sid.String)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, sid := range ids {
		if err := s.MaterializeSeries(userID, sid); err != nil {
			return err
		}
	}
	return nil
}

// MaterializeSeries ensures occurrences exist from today through horizon.
func (s *Store) MaterializeSeries(userID int64, seriesID string) error {
	// Prefer the template / earliest occurrence as the structure source
	row := s.db.QueryRow(checklistSelect+`
WHERE series_id=? AND user_id=?
ORDER BY CASE WHEN id = template_id THEN 0 ELSE 1 END, occurrence_date ASC
LIMIT 1`, seriesID, userID)
	template, err := s.scanChecklist(row)
	if err != nil {
		return err
	}
	if template.RepeatRule == models.RepeatNone {
		return nil
	}
	items, err := s.listItems(template.ID)
	if err != nil {
		return err
	}
	// Prefer latest occurrence's items as structure source (forward sync already applied)
	latest, err := s.latestSeriesChecklist(userID, seriesID)
	if err == nil && latest != nil {
		li, lerr := s.listItems(latest.ID)
		if lerr == nil {
			items = li
			// Use latest title/time but keep series rule from template/propagated fields
			template.Title = latest.Title
			template.DueTime = latest.DueTime
			template.RepeatRule = latest.RepeatRule
			template.RepeatWeekdays = latest.RepeatWeekdays
			template.RepeatHorizon = latest.RepeatHorizon
			template.NotifyEnabled = latest.NotifyEnabled
			template.NotifyOffsets = latest.NotifyOffsets
			template.NotifyTZ = latest.NotifyTZ
		}
	}

	horizon := template.RepeatHorizon
	if horizon <= 0 {
		horizon = 14
	}
	today, _ := parseDate(todayDate())
	end := today.AddDate(0, 0, horizon)

	existing, err := s.seriesOccurrenceDates(userID, seriesID)
	if err != nil {
		return err
	}

	anchor := today
	if template.OccurrenceDate != nil {
		if d, err := parseDate(*template.OccurrenceDate); err == nil {
			anchor = d
		}
	}

	for d := today; !d.After(end); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		if existing[ds] {
			continue
		}
		if !matchesRepeat(template.RepeatRule, template.RepeatWeekdays, anchor, d) {
			continue
		}
		if err := s.insertOccurrence(userID, template, items, ds); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) latestSeriesChecklist(userID int64, seriesID string) (*models.Checklist, error) {
	row := s.db.QueryRow(checklistSelect+`
WHERE series_id=? AND user_id=?
ORDER BY occurrence_date DESC LIMIT 1`, seriesID, userID)
	return s.scanChecklist(row)
}

func (s *Store) seriesOccurrenceDates(userID int64, seriesID string) (map[string]bool, error) {
	rows, err := s.db.Query(`
SELECT occurrence_date FROM checklists
WHERE series_id=? AND user_id=? AND occurrence_date IS NOT NULL`, seriesID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d sql.NullString
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		if d.Valid {
			out[d.String] = true
		}
	}
	return out, rows.Err()
}

func matchesRepeat(rule string, weekdays []int, anchor, day time.Time) bool {
	switch rule {
	case models.RepeatDaily:
		return true
	case models.RepeatWeekly:
		if len(weekdays) > 0 {
			wd := int(day.Weekday())
			for _, w := range weekdays {
				if w == wd {
					return true
				}
			}
			return false
		}
		return day.Weekday() == anchor.Weekday()
	case models.RepeatWeekdays:
		wd := int(day.Weekday())
		for _, w := range weekdays {
			if w == wd {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (s *Store) insertOccurrence(userID int64, template *models.Checklist, items []models.ChecklistItem, occDate string) error {
	t := now()
	id := uuid.NewString()
	seriesID := template.SeriesID
	if seriesID == nil {
		return fmt.Errorf("missing series")
	}
	templateID := template.TemplateID
	if templateID == nil {
		templateID = &template.ID
	}
	// Do not auto-fill due_date with the occurrence day — leave empty unless the template has one.
	var dueDate *string
	if template.DueDate != nil {
		dueDate = &occDate
	}
	ne := 0
	if template.NotifyEnabled {
		ne = 1
	}
	_, err := s.db.Exec(`
INSERT INTO checklists (
  id, user_id, title, due_date, due_time, series_id, template_id, occurrence_date,
  repeat_rule, repeat_weekdays, repeat_horizon,
  notify_enabled, notify_offsets, notify_tz,
  created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, template.Title, nullStr(dueDate), nullStr(template.DueTime),
		nullStr(seriesID), nullStr(templateID), occDate,
		template.RepeatRule, encodeWeekdays(template.RepeatWeekdays), template.RepeatHorizon,
		ne, encodeOffsets(template.NotifyOffsets), template.NotifyTZ,
		fmtTime(t), fmtTime(t),
	)
	if err != nil {
		return err
	}
	for _, src := range items {
		key := src.TemplateItemKey
		if key == nil {
			k := uuid.NewString()
			key = &k
			_, _ = s.db.Exec(`UPDATE checklist_items SET template_item_key=? WHERE id=?`, k, src.ID)
		}
		var itemDue *string
		if src.DueDate != nil {
			itemDue = &occDate
		}
		_, err := s.db.Exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
) VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), id, src.Text, src.Position,
			nullStr(itemDue), nullStr(src.DueTime), nullStr(key),
			fmtTime(t), fmtTime(t),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListNotifyCandidates returns checklists with notifications enabled (with items).
func (s *Store) ListNotifyCandidates() ([]models.Checklist, error) {
	rows, err := s.db.Query(checklistSelect + ` WHERE notify_enabled=1`)
	if err != nil {
		return nil, err
	}
	var out []models.Checklist
	for rows.Next() {
		c, err := s.scanChecklist(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range out {
		items, err := s.listItems(out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
	}
	if out == nil {
		out = []models.Checklist{}
	}
	return out, nil
}

// TryLogNotification inserts a dedupe row. Returns true if this is the first send.
// itemID empty string means list-level (SQLite UNIQUE treats NULLs as distinct).
func (s *Store) TryLogNotification(userID int64, checklistID string, itemID *string, offsetKey, fireDate string) (bool, error) {
	itemVal := ""
	if itemID != nil {
		itemVal = *itemID
	}
	res, err := s.db.Exec(`
INSERT OR IGNORE INTO notification_log (id, user_id, checklist_id, item_id, offset_key, fire_date, sent_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), userID, checklistID, itemVal, offsetKey, fireDate, fmtTime(now()),
	)
	if err != nil {
		return false, err
	}
	aff, _ := res.RowsAffected()
	return aff > 0, nil
}
