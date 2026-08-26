package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xooshe/xoo/api/internal/models"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Store struct {
	db *sql.DB
}

// Open connects to Postgres using a DSN (DATABASE_URL).
func Open(dsn string) (*Store, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	d, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(25)
	d.SetMaxIdleConns(5)
	d.SetConnMaxLifetime(time.Hour)
	if err := d.Ping(); err != nil {
		_ = d.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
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

// rebind converts ? placeholders to Postgres $1, $2, ...
func rebind(query string) string {
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func (s *Store) exec(query string, args ...any) (sql.Result, error) {
	return s.db.Exec(rebind(query), args...)
}

func (s *Store) query(query string, args ...any) (*sql.Rows, error) {
	return s.db.Query(rebind(query), args...)
}

func (s *Store) queryRow(query string, args ...any) *sql.Row {
	return s.db.QueryRow(rebind(query), args...)
}

func txExec(tx *sql.Tx, query string, args ...any) (sql.Result, error) {
	return tx.Exec(rebind(query), args...)
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
  telegram_id BIGINT PRIMARY KEY,
  tg_username TEXT NOT NULL DEFAULT '',
  first_name TEXT NOT NULL DEFAULT '',
  last_seen TEXT NOT NULL,
  login_username TEXT,
  password_hash TEXT
)`,
		`CREATE TABLE IF NOT EXISTS notes (
  id TEXT PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(telegram_id),
  title TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS checklists (
  id TEXT PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(telegram_id),
  title TEXT NOT NULL DEFAULT '',
  due_date TEXT,
  due_time TEXT,
  series_id TEXT,
  template_id TEXT,
  occurrence_date TEXT,
  repeat_rule TEXT NOT NULL DEFAULT 'none',
  repeat_weekdays TEXT,
  repeat_horizon INTEGER NOT NULL DEFAULT 30,
  notify_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  notify_offsets TEXT,
  notify_tz TEXT NOT NULL DEFAULT 'UTC',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS checklist_items (
  id TEXT PRIMARY KEY,
  checklist_id TEXT NOT NULL REFERENCES checklists(id) ON DELETE CASCADE,
  text TEXT NOT NULL DEFAULT '',
  done BOOLEAN NOT NULL DEFAULT FALSE,
  position INTEGER NOT NULL DEFAULT 0,
  due_date TEXT,
  due_time TEXT,
  template_item_key TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS notification_log (
  id TEXT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  checklist_id TEXT NOT NULL,
  item_id TEXT NOT NULL DEFAULT '',
  offset_key TEXT NOT NULL,
  fire_date TEXT NOT NULL,
  sent_at TEXT NOT NULL,
  UNIQUE (checklist_id, item_id, offset_key, fire_date)
)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_user ON notes(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_checklists_user ON checklists(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_items_checklist ON checklist_items(checklist_id)`,
		`CREATE INDEX IF NOT EXISTS idx_checklists_series ON checklists(series_id)`,
		`CREATE INDEX IF NOT EXISTS idx_checklists_occurrence ON checklists(user_id, occurrence_date)`,
		`CREATE INDEX IF NOT EXISTS idx_checklists_notify ON checklists(notify_enabled)`,
		`CREATE TABLE IF NOT EXISTS series_skips (
  series_id TEXT NOT NULL,
  user_id BIGINT NOT NULL,
  skip_date TEXT NOT NULL,
  PRIMARY KEY (series_id, skip_date)
)`,
		`CREATE INDEX IF NOT EXISTS idx_series_skips_user ON series_skips(user_id, series_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.exec(stmt); err != nil {
			return err
		}
	}
	if err := s.migrateChecklistSeries(); err != nil {
		return err
	}
	if err := s.migrateUsersAuth(); err != nil {
		return err
	}
	if err := s.migratePasswordResets(); err != nil {
		return err
	}
	return s.migrateWorkspaces()
}

func (s *Store) migrateChecklistSeries() error {
	_, err := s.exec(`ALTER TABLE checklists ADD COLUMN IF NOT EXISTS repeat_until TEXT`)
	return err
}

// migrateUsersAuth upgrades older users tables (username → tg_username, credential cols).
func (s *Store) migrateUsersAuth() error {
	alter := []string{
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS login_username TEXT`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash TEXT`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS tg_username TEXT NOT NULL DEFAULT ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_login_username ON users (login_username) WHERE login_username IS NOT NULL AND login_username <> ''`,
	}
	for _, stmt := range alter {
		if _, err := s.exec(stmt); err != nil {
			return err
		}
	}
	// Copy legacy username → tg_username when the old column still exists.
	_, _ = s.exec(`
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'public' AND table_name = 'users' AND column_name = 'username'
  ) THEN
    UPDATE users SET tg_username = username WHERE (tg_username IS NULL OR tg_username = '') AND username IS NOT NULL;
  END IF;
END $$`)
	return nil
}

func (s *Store) migratePasswordResets() error {
	_, err := s.exec(`
CREATE TABLE IF NOT EXISTS password_resets (
  telegram_id BIGINT PRIMARY KEY REFERENCES users(telegram_id) ON DELETE CASCADE,
  code_hash TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
)`)
	return err
}

func (s *Store) migrateWorkspaces() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS workspaces (
  id TEXT PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(telegram_id),
  parent_id TEXT REFERENCES workspaces(id),
  title TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`,
		`CREATE INDEX IF NOT EXISTS idx_workspaces_user_parent ON workspaces(user_id, parent_id)`,
		`ALTER TABLE notes ADD COLUMN IF NOT EXISTS workspace_id TEXT REFERENCES workspaces(id)`,
		`ALTER TABLE checklists ADD COLUMN IF NOT EXISTS workspace_id TEXT REFERENCES workspaces(id)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_workspace ON notes(user_id, workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_checklists_workspace ON checklists(user_id, workspace_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.exec(stmt); err != nil {
			return err
		}
	}
	return nil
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
		models.Notify1h:    true,
		models.Notify1d:    true,
	}
	seen := map[string]bool{}
	var out []string
	var lead string
	for _, o := range offsets {
		o = strings.TrimSpace(o)
		if o == "" || seen[o] {
			continue
		}
		if allowed[o] {
			seen[o] = true
			out = append(out, o)
			continue
		}
		if n, ok := leadMinutes(o); ok {
			lead = fmt.Sprintf("%dm", n)
			seen[o] = true
		}
	}
	if lead != "" {
		out = append(out, lead)
	}
	return out
}

func leadMinutes(key string) (int, bool) {
	if !strings.HasSuffix(key, "m") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(key, "m"))
	if err != nil || n < 5 || n > 180 || n%5 != 0 {
		return 0, false
	}
	return n, true
}

func clampHorizon(h int) int {
	if h <= 0 {
		return 30
	}
	if h > 366 {
		return 366
	}
	return h
}

func normalizeMonthdays(days []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, d := range days {
		if d < 1 || d > 31 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func lastDayOfMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
}

func matchesMonthDay(dom int, day time.Time) bool {
	n := day.Day()
	if n == dom {
		return true
	}
	last := lastDayOfMonth(day)
	return dom > last && n == last
}

func untilFromStart(start string, horizon int) *string {
	d, err := parseDate(start)
	if err != nil {
		return nil
	}
	horizon = clampHorizon(horizon)
	u := d.AddDate(0, 0, horizon-1).Format("2006-01-02")
	return &u
}

func normalizeRepeatRule(rule string) string {
	switch rule {
	case models.RepeatDaily, models.RepeatWeekly, models.RepeatMonthly, models.RepeatWeekdays:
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
	_, err := s.exec(`
INSERT INTO users (telegram_id, tg_username, first_name, last_seen)
VALUES (?, ?, ?, ?)
ON CONFLICT(telegram_id) DO UPDATE SET
  tg_username=excluded.tg_username,
  first_name=excluded.first_name,
  last_seen=excluded.last_seen
`, u.TelegramID, u.Username, u.FirstName, fmtTime(u.LastSeen))
	return err
}

func (s *Store) GetUser(id int64) (*models.User, error) {
	row := s.queryRow(`
SELECT telegram_id, tg_username, first_name, last_seen, login_username, password_hash
FROM users WHERE telegram_id=?`, id)
	return scanUser(row)
}

func (s *Store) GetUserByLoginUsername(login string) (*models.User, string, error) {
	row := s.queryRow(`
SELECT telegram_id, tg_username, first_name, last_seen, login_username, password_hash
FROM users WHERE login_username=?`, strings.ToLower(strings.TrimSpace(login)))
	var u models.User
	var lastSeen string
	var loginU, hash sql.NullString
	if err := row.Scan(&u.TelegramID, &u.Username, &u.FirstName, &lastSeen, &loginU, &hash); err != nil {
		return nil, "", err
	}
	u.LastSeen = parseTime(lastSeen)
	if loginU.Valid && loginU.String != "" {
		v := loginU.String
		u.LoginUsername = &v
	}
	u.HasPassword = hash.Valid && hash.String != ""
	h := ""
	if hash.Valid {
		h = hash.String
	}
	return &u, h, nil
}

func scanUser(row interface {
	Scan(dest ...any) error
}) (*models.User, error) {
	var u models.User
	var lastSeen string
	var login, hash sql.NullString
	if err := row.Scan(&u.TelegramID, &u.Username, &u.FirstName, &lastSeen, &login, &hash); err != nil {
		return nil, err
	}
	u.LastSeen = parseTime(lastSeen)
	if login.Valid && login.String != "" {
		v := login.String
		u.LoginUsername = &v
	}
	u.HasPassword = hash.Valid && hash.String != ""
	return &u, nil
}

func (s *Store) GetPasswordHash(telegramID int64) (string, error) {
	var hash sql.NullString
	err := s.queryRow(`SELECT password_hash FROM users WHERE telegram_id=?`, telegramID).Scan(&hash)
	if err != nil {
		return "", err
	}
	if !hash.Valid {
		return "", nil
	}
	return hash.String, nil
}

func (s *Store) SetUserCredentials(telegramID int64, loginUsername, passwordHash string) error {
	res, err := s.exec(`
UPDATE users SET login_username=?, password_hash=? WHERE telegram_id=?`,
		loginUsername, passwordHash, telegramID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) LoginUsernameTaken(login string, exceptTelegramID int64) (bool, error) {
	var id int64
	err := s.queryRow(`
SELECT telegram_id FROM users WHERE login_username=? AND telegram_id <> ?`,
		login, exceptTelegramID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

type PasswordReset struct {
	TelegramID int64
	CodeHash   string
	ExpiresAt  time.Time
	Attempts   int
}

func (s *Store) PutPasswordReset(telegramID int64, codeHash string, expires time.Time) error {
	now := fmtTime(time.Now())
	_, err := s.exec(`
INSERT INTO password_resets (telegram_id, code_hash, expires_at, attempts, created_at)
VALUES (?, ?, ?, 0, ?)
ON CONFLICT (telegram_id) DO UPDATE SET
  code_hash = EXCLUDED.code_hash,
  expires_at = EXCLUDED.expires_at,
  attempts = 0,
  created_at = EXCLUDED.created_at`,
		telegramID, codeHash, fmtTime(expires), now)
	return err
}

func (s *Store) GetPasswordReset(telegramID int64) (*PasswordReset, error) {
	var row PasswordReset
	var exp string
	err := s.queryRow(`
SELECT telegram_id, code_hash, expires_at, attempts
FROM password_resets WHERE telegram_id=?`, telegramID).Scan(
		&row.TelegramID, &row.CodeHash, &exp, &row.Attempts)
	if err != nil {
		return nil, err
	}
	row.ExpiresAt = parseTime(exp)
	return &row, nil
}

func (s *Store) IncrementResetAttempts(telegramID int64) (int, error) {
	var attempts int
	err := s.queryRow(`
UPDATE password_resets SET attempts = attempts + 1
WHERE telegram_id=?
RETURNING attempts`, telegramID).Scan(&attempts)
	if err != nil {
		return 0, err
	}
	return attempts, nil
}

func (s *Store) DeletePasswordReset(telegramID int64) error {
	_, err := s.exec(`DELETE FROM password_resets WHERE telegram_id=?`, telegramID)
	return err
}

func (s *Store) ListNotes(userID int64) ([]models.Note, error) {
	rows, err := s.query(`
SELECT id, user_id, workspace_id, title, body, created_at, updated_at
FROM notes WHERE user_id=? ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	if out == nil {
		out = []models.Note{}
	}
	return out, rows.Err()
}

func (s *Store) GetNote(userID int64, id string) (*models.Note, error) {
	row := s.queryRow(`
SELECT id, user_id, workspace_id, title, body, created_at, updated_at
FROM notes WHERE id=? AND user_id=?`, id, userID)
	return scanNote(row)
}

func scanNote(row interface {
	Scan(dest ...any) error
}) (*models.Note, error) {
	var n models.Note
	var ws sql.NullString
	var cAt, uAt string
	if err := row.Scan(&n.ID, &n.UserID, &ws, &n.Title, &n.Body, &cAt, &uAt); err != nil {
		return nil, err
	}
	n.WorkspaceID = scanNullStr(ws)
	n.CreatedAt = parseTime(cAt)
	n.UpdatedAt = parseTime(uAt)
	return &n, nil
}

func (s *Store) CreateNote(userID int64, title, body string, workspaceID *string) (*models.Note, error) {
	workspaceID = emptyToNil(workspaceID)
	if err := s.assertWorkspaceParent(userID, workspaceID); err != nil {
		return nil, err
	}
	t := now()
	n := &models.Note{
		ID:          uuid.NewString(),
		UserID:      userID,
		WorkspaceID: workspaceID,
		Title:       title,
		Body:        body,
		CreatedAt:   t,
		UpdatedAt:   t,
	}
	_, err := s.exec(`
INSERT INTO notes (id, user_id, workspace_id, title, body, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`, n.ID, n.UserID, nullStr(n.WorkspaceID), n.Title, n.Body, fmtTime(n.CreatedAt), fmtTime(n.UpdatedAt))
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
	_, err = s.exec(`UPDATE notes SET title=?, body=?, updated_at=? WHERE id=? AND user_id=?`,
		n.Title, n.Body, fmtTime(n.UpdatedAt), id, userID)
	if err != nil {
		return nil, err
	}
	return n, nil
}

func (s *Store) DeleteNote(userID int64, id string) error {
	res, err := s.exec(`DELETE FROM notes WHERE id=? AND user_id=?`, id, userID)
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
       repeat_rule, repeat_weekdays, repeat_horizon, repeat_until,
       notify_enabled, notify_offsets, notify_tz,
       created_at, updated_at, workspace_id
FROM checklists`

func (s *Store) scanChecklist(row interface {
	Scan(dest ...any) error
}) (*models.Checklist, error) {
	var c models.Checklist
	var dueDate, dueTime, seriesID, templateID, occDate, weekdays, offsets, tz, until, workspaceID sql.NullString
	var cAt, uAt string
	var horizon sql.NullInt64
	var notifyEnabled bool
	var rule sql.NullString
	if err := row.Scan(
		&c.ID, &c.UserID, &c.Title,
		&dueDate, &dueTime, &seriesID, &templateID, &occDate,
		&rule, &weekdays, &horizon, &until,
		&notifyEnabled, &offsets, &tz,
		&cAt, &uAt, &workspaceID,
	); err != nil {
		return nil, err
	}
	c.WorkspaceID = scanNullStr(workspaceID)
	c.DueDate = scanNullStr(dueDate)
	c.DueTime = scanNullStr(dueTime)
	c.SeriesID = scanNullStr(seriesID)
	c.TemplateID = scanNullStr(templateID)
	c.OccurrenceDate = scanNullStr(occDate)
	c.RepeatUntil = scanNullStr(until)
	c.RepeatRule = models.RepeatNone
	if rule.Valid && rule.String != "" {
		c.RepeatRule = normalizeRepeatRule(rule.String)
	}
	c.RepeatWeekdays = decodeWeekdays(weekdays)
	c.RepeatHorizon = 30
	if horizon.Valid && horizon.Int64 > 0 {
		c.RepeatHorizon = clampHorizon(int(horizon.Int64))
	}
	c.NotifyEnabled = notifyEnabled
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
	rows, err := s.query(checklistSelect+` WHERE user_id=? ORDER BY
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
	row := s.queryRow(checklistSelect+` WHERE id=? AND user_id=?`, id, userID)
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
	if err := s.attachSeriesInfo(userID, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Store) CreateChecklist(userID int64, in models.ChecklistInput) (*models.Checklist, error) {
	t := now()
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Checklist"
	}
	dueDate := normalizeDate(in.DueDate)
	var dueTime *string
	rule := models.RepeatNone
	if in.RepeatRule != nil {
		rule = normalizeRepeatRule(*in.RepeatRule)
	}
	weekdays := []int{}
	if in.RepeatWeekdays != nil {
		if rule == models.RepeatWeekly {
			weekdays = normalizeWeekdays(*in.RepeatWeekdays)
		} else if rule == models.RepeatWeekdays {
			weekdays = normalizeMonthdays(*in.RepeatWeekdays)
		}
	}
	horizon := 30
	if in.RepeatHorizon != nil {
		horizon = clampHorizon(*in.RepeatHorizon)
	}

	id := uuid.NewString()
	workspaceID := emptyToNil(in.WorkspaceID)
	if in.ClearWorkspace {
		workspaceID = nil
	}
	if err := s.assertWorkspaceParent(userID, workspaceID); err != nil {
		return nil, err
	}
	occ := dueDate
	if rule != models.RepeatNone {
		if dueDate == nil {
			today := todayDate()
			dueDate = &today
		}
		occ = dueDate
		today := todayDate()
		if occ != nil && *occ < today {
			occ = &today
		}
	}

	var seriesID, templateID *string
	if rule != models.RepeatNone {
		seriesID = &id
		templateID = &id
		if rule == models.RepeatWeekly && len(weekdays) == 0 && dueDate != nil {
			if d, err := parseDate(*dueDate); err == nil {
				weekdays = []int{int(d.Weekday())}
			}
		}
		if rule == models.RepeatWeekdays && len(weekdays) == 0 && dueDate != nil {
			if d, err := parseDate(*dueDate); err == nil {
				weekdays = []int{d.Day()}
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
		WorkspaceID:    workspaceID,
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
	if rule != models.RepeatNone && dueDate != nil {
		c.RepeatUntil = untilFromStart(*dueDate, horizon)
	}

	_, err := s.exec(`
INSERT INTO checklists (
  id, user_id, title, due_date, due_time, series_id, template_id, occurrence_date,
  repeat_rule, repeat_weekdays, repeat_horizon, repeat_until,
  notify_enabled, notify_offsets, notify_tz,
  created_at, updated_at, workspace_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.UserID, c.Title, nullStr(c.DueDate), nullStr(c.DueTime),
		nullStr(c.SeriesID), nullStr(c.TemplateID), nullStr(c.OccurrenceDate),
		c.RepeatRule, encodeWeekdays(c.RepeatWeekdays), c.RepeatHorizon, nullStr(c.RepeatUntil),
		c.NotifyEnabled, encodeOffsets(c.NotifyOffsets), c.NotifyTZ,
		fmtTime(c.CreatedAt), fmtTime(c.UpdatedAt), nullStr(c.WorkspaceID),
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
	c.DueTime = nil
	if in.RepeatHorizon != nil {
		c.RepeatHorizon = clampHorizon(*in.RepeatHorizon)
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
	scope := models.NormalizeApplyScope(in.ApplyScope, models.ScopeFuture)
	if in.RepeatRule != nil {
		c.RepeatRule = normalizeRepeatRule(*in.RepeatRule)
	}

	// Promote to series if enabling repeat
	if c.RepeatRule != models.RepeatNone && c.SeriesID == nil {
		sid := c.ID
		c.SeriesID = &sid
		c.TemplateID = &sid
		c.RepeatUntil = nil
		if c.DueDate == nil {
			today := todayDate()
			c.DueDate = &today
		}
		if c.OccurrenceDate == nil {
			c.OccurrenceDate = c.DueDate
			today := todayDate()
			if c.OccurrenceDate != nil && *c.OccurrenceDate < today {
				c.OccurrenceDate = &today
			}
		}
	}
	if c.RepeatRule == models.RepeatMonthly {
		c.RepeatWeekdays = nil
	}
	if in.RepeatWeekdays != nil {
		switch c.RepeatRule {
		case models.RepeatWeekly:
			c.RepeatWeekdays = normalizeWeekdays(*in.RepeatWeekdays)
		case models.RepeatWeekdays:
			c.RepeatWeekdays = normalizeMonthdays(*in.RepeatWeekdays)
		default:
			c.RepeatWeekdays = nil
		}
	}
	if c.RepeatRule == models.RepeatWeekly && len(c.RepeatWeekdays) == 0 {
		base := c.DueDate
		if base == nil {
			base = c.OccurrenceDate
		}
		if base != nil {
			if d, err := parseDate(*base); err == nil {
				c.RepeatWeekdays = []int{int(d.Weekday())}
			}
		}
	}
	if c.RepeatRule == models.RepeatWeekdays && len(c.RepeatWeekdays) == 0 {
		base := c.DueDate
		if base == nil {
			base = c.OccurrenceDate
		}
		if base != nil {
			if d, err := parseDate(*base); err == nil {
				c.RepeatWeekdays = []int{d.Day()}
			}
		}
	}
	if c.RepeatRule == models.RepeatWeekdays && len(c.RepeatWeekdays) == 0 {
		c.RepeatRule = models.RepeatNone
	}
	c.RepeatHorizon = clampHorizon(c.RepeatHorizon)
	if c.RepeatRule != models.RepeatNone && c.DueDate == nil {
		today := todayDate()
		c.DueDate = &today
	}
	if c.RepeatRule != models.RepeatNone && c.DueDate != nil {
		c.RepeatUntil = untilFromStart(*c.DueDate, c.RepeatHorizon)
	}

	if c.RepeatRule == models.RepeatNone && prevRule != models.RepeatNone && c.SeriesID != nil {
		if scope == models.ScopeThis {
			scope = models.ScopeFuture
		}
		if err := s.stopRepeat(userID, c, scope); err != nil {
			return nil, err
		}
		return s.GetChecklist(userID, id)
	}

	c.UpdatedAt = now()
	_, err = s.exec(`
UPDATE checklists SET
  title=?, due_date=?, due_time=?, series_id=?, template_id=?, occurrence_date=?,
  repeat_rule=?, repeat_weekdays=?, repeat_horizon=?, repeat_until=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=?
WHERE id=? AND user_id=?`,
		c.Title, nullStr(c.DueDate), nullStr(c.DueTime),
		nullStr(c.SeriesID), nullStr(c.TemplateID), nullStr(c.OccurrenceDate),
		c.RepeatRule, encodeWeekdays(c.RepeatWeekdays), c.RepeatHorizon, nullStr(c.RepeatUntil),
		c.NotifyEnabled, encodeOffsets(c.NotifyOffsets), c.NotifyTZ,
		fmtTime(c.UpdatedAt), id, userID,
	)
	if err != nil {
		return nil, err
	}

	if c.SeriesID != nil && scope != models.ScopeThis {
		if scope == models.ScopeSeries {
			if err := s.syncChecklistMetaAll(userID, c); err != nil {
				return nil, err
			}
		} else {
			if err := s.forwardSyncChecklistMeta(userID, c); err != nil {
				return nil, err
			}
		}
		if c.RepeatRule != models.RepeatNone || prevRule != models.RepeatNone {
			if err := s.propagateRepeatRule(userID, *c.SeriesID, c, scope); err != nil {
				return nil, err
			}
			if err := s.pruneSeriesMismatches(userID, c, scope); err != nil {
				return nil, err
			}
			if err := s.MaterializeSeries(userID, *c.SeriesID); err != nil {
				return nil, err
			}
		}
	}

	return s.GetChecklist(userID, id)
}

func (s *Store) propagateRepeatRule(userID int64, seriesID string, source *models.Checklist, scope string) error {
	q := `
UPDATE checklists SET
  repeat_rule=?, repeat_weekdays=?, repeat_horizon=?, repeat_until=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  template_id=COALESCE(template_id, ?)
WHERE series_id=? AND user_id=?`
	args := []any{
		source.RepeatRule, encodeWeekdays(source.RepeatWeekdays), source.RepeatHorizon, nullStr(source.RepeatUntil),
		source.NotifyEnabled, encodeOffsets(source.NotifyOffsets), source.NotifyTZ,
		nullStr(source.TemplateID), seriesID, userID,
	}
	if scope == models.ScopeFuture && source.OccurrenceDate != nil {
		q += ` AND (occurrence_date >= ? OR id = ?)`
		args = append(args, *source.OccurrenceDate, source.ID)
	}
	_, err := s.exec(q, args...)
	return err
}

func (s *Store) forwardSyncChecklistMeta(userID int64, source *models.Checklist) error {
	if source.SeriesID == nil || source.OccurrenceDate == nil {
		return nil
	}
	rows, err := s.query(`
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
	for _, id := range ids {
		_, err := s.exec(`
UPDATE checklists SET title=?, due_date=?, due_time=NULL,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=? WHERE id=? AND user_id=?`,
			source.Title, nullStr(source.DueDate),
			source.NotifyEnabled, encodeOffsets(source.NotifyOffsets), source.NotifyTZ,
			fmtTime(now()), id, userID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) syncChecklistMetaAll(userID int64, source *models.Checklist) error {
	if source.SeriesID == nil {
		return nil
	}
	_, err := s.exec(`
UPDATE checklists SET title=?, due_date=?, due_time=NULL,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=?
WHERE series_id=? AND user_id=? AND id != ?`,
		source.Title, nullStr(source.DueDate),
		source.NotifyEnabled, encodeOffsets(source.NotifyOffsets), source.NotifyTZ,
		fmtTime(now()), *source.SeriesID, userID, source.ID)
	return err
}

func (s *Store) DeleteChecklist(userID int64, id string) error {
	return s.DeleteChecklistScoped(userID, id, models.ScopeThis)
}

func (s *Store) DeleteChecklistScoped(userID int64, id, scope string) error {
	n, err := s.DeleteChecklistsScoped(userID, []string{id}, scope)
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
	return s.DeleteChecklistsScoped(userID, ids, models.ScopeThis)
}

func (s *Store) DeleteChecklistsScoped(userID int64, ids []string, scope string) (int, error) {
	scope = models.NormalizeApplyScope(&scope, models.ScopeThis)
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

	deleted := 0
	for _, id := range unique {
		n, err := s.deleteOneScoped(userID, id, scope)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return deleted, err
		}
		deleted += n
	}
	return deleted, nil
}

// GetItemByID loads an item and verifies it belongs to the user.
func (s *Store) GetItemByID(userID int64, itemID string) (*models.ChecklistItem, error) {
	row := s.queryRow(`
SELECT i.id, i.checklist_id, i.text, i.done, i.position, i.due_date, i.due_time, i.template_item_key, i.created_at, i.updated_at
FROM checklist_items i
JOIN checklists c ON c.id = i.checklist_id
WHERE i.id=? AND c.user_id=?`, itemID, userID)
	var it models.ChecklistItem
	var dueDate, dueTime, key sql.NullString
	var cAtS, uAtS string
	if err := row.Scan(
		&it.ID, &it.ChecklistID, &it.Text, &it.Done, &it.Position,
		&dueDate, &dueTime, &key, &cAtS, &uAtS,
	); err != nil {
		return nil, err
	}
	it.DueDate = scanNullStr(dueDate)
	it.DueTime = scanNullStr(dueTime)
	it.TemplateItemKey = scanNullStr(key)
	it.CreatedAt = parseTime(cAtS)
	it.UpdatedAt = parseTime(uAtS)
	return &it, nil
}

func (s *Store) listItems(checklistID string) ([]models.ChecklistItem, error) {
	rows, err := s.query(`
SELECT id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
FROM checklist_items WHERE checklist_id=? ORDER BY position ASC, created_at ASC`, checklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ChecklistItem
	for rows.Next() {
		var it models.ChecklistItem
		var dueDate, dueTime, key sql.NullString
		var cAtS, uAtS string
		if err := rows.Scan(
			&it.ID, &it.ChecklistID, &it.Text, &it.Done, &it.Position,
			&dueDate, &dueTime, &key, &cAtS, &uAtS,
		); err != nil {
			return nil, err
		}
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
	_ = s.queryRow(`SELECT MAX(position) FROM checklist_items WHERE checklist_id=?`, checklistID).Scan(&maxPos)
	pos := 0
	if maxPos.Valid {
		pos = int(maxPos.Int64) + 1
	}
	t := now()
	key := uuid.NewString()
	dueTime := normalizeTime(in.DueTime)
	it := &models.ChecklistItem{
		ID:              uuid.NewString(),
		ChecklistID:     checklistID,
		Text:            text,
		Done:            false,
		Position:        pos,
		DueTime:         dueTime,
		TemplateItemKey: &key,
		CreatedAt:       t,
		UpdatedAt:       t,
	}
	_, err = s.exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
) VALUES (?, ?, ?, FALSE, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.ChecklistID, it.Text, it.Position,
		nullStr(it.DueDate), nullStr(it.DueTime), nullStr(it.TemplateItemKey),
		fmtTime(it.CreatedAt), fmtTime(it.UpdatedAt),
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(t), checklistID)

	scope := models.NormalizeApplyScope(in.ApplyScope, models.ScopeFuture)
	if parent.SeriesID != nil && parent.OccurrenceDate != nil && scope != models.ScopeThis {
		if err := s.propagateAddItem(userID, parent, it, scope); err != nil {
			return nil, err
		}
		_ = s.MaterializeSeries(userID, *parent.SeriesID)
	}
	return it, nil
}

func (s *Store) propagateAddItem(userID int64, parent *models.Checklist, src *models.ChecklistItem, scope string) error {
	q := `
SELECT id, occurrence_date FROM checklists
WHERE series_id=? AND user_id=? AND id != ?`
	args := []any{*parent.SeriesID, userID, parent.ID}
	if scope != models.ScopeSeries && parent.OccurrenceDate != nil {
		q += ` AND occurrence_date > ?`
		args = append(args, *parent.OccurrenceDate)
	}
	rows, err := s.query(q, args...)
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
		_, err := s.exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
)
SELECT ?, ?, ?, FALSE, ?, ?, ?, ?, ?, ?
WHERE NOT EXISTS (
  SELECT 1 FROM checklist_items WHERE checklist_id=? AND template_item_key=?
)`,
			uuid.NewString(), l.id, src.Text, src.Position,
			nil, nullStr(src.DueTime), nullStr(src.TemplateItemKey),
			fmtTime(t), fmtTime(t),
			l.id, nullStr(src.TemplateItemKey),
		)
		if err != nil {
			return err
		}
		_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(t), l.id)
	}
	return nil
}

func (s *Store) UpdateItem(userID int64, checklistID, itemID string, in models.ItemInput) (*models.ChecklistItem, error) {
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return nil, err
	}
	row := s.queryRow(`
SELECT id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
FROM checklist_items WHERE id=? AND checklist_id=?`, itemID, checklistID)
	var it models.ChecklistItem
	var dueDate, dueTime, key sql.NullString
	var cAt, uAt string
	if err := row.Scan(
		&it.ID, &it.ChecklistID, &it.Text, &it.Done, &it.Position,
		&dueDate, &dueTime, &key, &cAt, &uAt,
	); err != nil {
		return nil, err
	}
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
	it.DueDate = nil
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
	_, err = s.exec(`
UPDATE checklist_items SET text=?, done=?, due_date=?, due_time=?, template_item_key=?, updated_at=?
WHERE id=? AND checklist_id=?`,
		it.Text, it.Done, nullStr(it.DueDate), nullStr(it.DueTime), nullStr(it.TemplateItemKey),
		fmtTime(it.UpdatedAt), itemID, checklistID,
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(it.UpdatedAt), checklistID)

	if structureChanged && parent.SeriesID != nil && parent.OccurrenceDate != nil && it.TemplateItemKey != nil {
		scope := models.NormalizeApplyScope(in.ApplyScope, models.ScopeFuture)
		if scope != models.ScopeThis {
			if err := s.propagateUpdateItem(userID, parent, &it, scope); err != nil {
				return nil, err
			}
		}
	}
	return &it, nil
}

func (s *Store) propagateUpdateItem(userID int64, parent *models.Checklist, src *models.ChecklistItem, scope string) error {
	q := `
SELECT c.id, c.occurrence_date, i.id
FROM checklists c
JOIN checklist_items i ON i.checklist_id = c.id AND i.template_item_key = ?
WHERE c.series_id=? AND c.user_id=? AND c.id != ?`
	args := []any{*src.TemplateItemKey, *parent.SeriesID, userID, parent.ID}
	if scope != models.ScopeSeries && parent.OccurrenceDate != nil {
		q += ` AND c.occurrence_date > ?`
		args = append(args, *parent.OccurrenceDate)
	}
	rows, err := s.query(q, args...)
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
		_, err := s.exec(`
UPDATE checklist_items SET text=?, position=?, due_date=NULL, due_time=?, updated_at=?
WHERE id=? AND checklist_id=?`,
			src.Text, src.Position, nullStr(src.DueTime), fmtTime(nowTS), t.itemID, t.checklistID,
		)
		if err != nil {
			return err
		}
		_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(nowTS), t.checklistID)
	}
	return nil
}

func (s *Store) ReorderItems(userID int64, checklistID string, ids []string, applyScope *string) ([]models.ChecklistItem, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("item_ids required")
	}
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return nil, err
	}
	current, err := s.listItems(checklistID)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(current) {
		return nil, fmt.Errorf("item_ids must include every item")
	}
	byID := make(map[string]models.ChecklistItem, len(current))
	for _, it := range current {
		byID[it.ID] = it
	}
	seen := make(map[string]struct{}, len(ids))
	ordered := make([]models.ChecklistItem, 0, len(ids))
	t := now()
	for i, id := range ids {
		it, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown item")
		}
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("duplicate item")
		}
		seen[id] = struct{}{}
		if it.TemplateItemKey == nil {
			k := uuid.NewString()
			it.TemplateItemKey = &k
			if _, err := s.exec(`UPDATE checklist_items SET template_item_key=? WHERE id=?`, k, it.ID); err != nil {
				return nil, err
			}
		}
		it.Position = i
		it.UpdatedAt = t
		if _, err := s.exec(
			`UPDATE checklist_items SET position=?, updated_at=? WHERE id=? AND checklist_id=?`,
			i, fmtTime(t), it.ID, checklistID,
		); err != nil {
			return nil, err
		}
		ordered = append(ordered, it)
	}
	_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(t), checklistID)

	scope := models.NormalizeApplyScope(applyScope, models.ScopeFuture)
	if parent.SeriesID != nil && parent.OccurrenceDate != nil && scope != models.ScopeThis {
		if err := s.propagateReorder(userID, parent, ordered, scope); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func (s *Store) propagateReorder(userID int64, parent *models.Checklist, ordered []models.ChecklistItem, scope string) error {
	nowTS := now()
	for _, src := range ordered {
		if src.TemplateItemKey == nil {
			continue
		}
		q := `
SELECT c.id, i.id
FROM checklists c
JOIN checklist_items i ON i.checklist_id = c.id AND i.template_item_key = ?
WHERE c.series_id=? AND c.user_id=? AND c.id != ?`
		args := []any{*src.TemplateItemKey, *parent.SeriesID, userID, parent.ID}
		if scope != models.ScopeSeries && parent.OccurrenceDate != nil {
			q += ` AND c.occurrence_date > ?`
			args = append(args, *parent.OccurrenceDate)
		}
		rows, err := s.query(q, args...)
		if err != nil {
			return err
		}
		type target struct {
			checklistID string
			itemID      string
		}
		var targets []target
		for rows.Next() {
			var t target
			if err := rows.Scan(&t.checklistID, &t.itemID); err != nil {
				rows.Close()
				return err
			}
			targets = append(targets, t)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, t := range targets {
			if _, err := s.exec(
				`UPDATE checklist_items SET position=?, updated_at=? WHERE id=? AND checklist_id=?`,
				src.Position, fmtTime(nowTS), t.itemID, t.checklistID,
			); err != nil {
				return err
			}
			_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(nowTS), t.checklistID)
		}
	}
	return nil
}

func (s *Store) DeleteItem(userID int64, checklistID, itemID string, applyScope *string) error {
	parent, err := s.GetChecklist(userID, checklistID)
	if err != nil {
		return err
	}
	var key sql.NullString
	err = s.queryRow(
		`SELECT template_item_key FROM checklist_items WHERE id=? AND checklist_id=?`,
		itemID, checklistID,
	).Scan(&key)
	if err != nil {
		return err
	}
	res, err := s.exec(`DELETE FROM checklist_items WHERE id=? AND checklist_id=?`, itemID, checklistID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return sql.ErrNoRows
	}
	_, _ = s.exec(`UPDATE checklists SET updated_at=? WHERE id=?`, fmtTime(now()), checklistID)

	if key.Valid && key.String != "" && parent.SeriesID != nil && parent.OccurrenceDate != nil {
		scope := models.NormalizeApplyScope(applyScope, models.ScopeFuture)
		if scope != models.ScopeThis {
			q := `
DELETE FROM checklist_items WHERE template_item_key=? AND checklist_id IN (
  SELECT id FROM checklists
  WHERE series_id=? AND user_id=? AND id != ?`
			args := []any{key.String, *parent.SeriesID, userID, parent.ID}
			if scope != models.ScopeSeries {
				q += ` AND occurrence_date > ?`
				args = append(args, *parent.OccurrenceDate)
			}
			q += `)`
			if _, err = s.exec(q, args...); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnsureAllSeries materializes every repeating series for a user (lazy on list).
func (s *Store) EnsureAllSeries(userID int64) error {
	rows, err := s.query(`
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

// MaterializeSeries ensures occurrences exist from today through repeat_until.
func (s *Store) MaterializeSeries(userID int64, seriesID string) error {
	// Prefer the template / earliest occurrence as the structure source
	row := s.queryRow(checklistSelect+`
WHERE series_id=? AND user_id=?
ORDER BY CASE WHEN id = template_id THEN 0 ELSE 1 END, occurrence_date ASC
LIMIT 1`, seriesID, userID)
	template, err := s.scanChecklist(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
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
			template.DueDate = latest.DueDate
			template.RepeatRule = latest.RepeatRule
			template.RepeatWeekdays = latest.RepeatWeekdays
			template.RepeatHorizon = latest.RepeatHorizon
			template.RepeatUntil = latest.RepeatUntil
			template.NotifyEnabled = latest.NotifyEnabled
			template.NotifyOffsets = latest.NotifyOffsets
			template.NotifyTZ = latest.NotifyTZ
		}
	}

	horizon := clampHorizon(template.RepeatHorizon)
	today, _ := parseDate(todayDate())
	begin := today
	if template.DueDate != nil {
		if sd, err := parseDate(*template.DueDate); err == nil && sd.After(today) {
			begin = sd
		}
	}
	until := template.RepeatUntil
	if latest != nil && latest.RepeatUntil != nil {
		until = latest.RepeatUntil
	}
	end := begin.AddDate(0, 0, horizon-1)
	if until != nil {
		if ud, err := parseDate(*until); err == nil {
			end = ud
		}
	} else if template.DueDate != nil {
		if u := untilFromStart(*template.DueDate, horizon); u != nil {
			if ud, err := parseDate(*u); err == nil && ud.After(end) {
				end = ud
			}
		}
	}
	if end.Before(begin) {
		return nil
	}

	existing, err := s.seriesOccurrenceDates(userID, seriesID)
	if err != nil {
		return err
	}
	skips, err := s.seriesSkipDates(userID, seriesID)
	if err != nil {
		return err
	}

	anchor := today
	if template.OccurrenceDate != nil {
		if d, err := parseDate(*template.OccurrenceDate); err == nil {
			anchor = d
		}
	}
	if template.DueDate != nil {
		if d, err := parseDate(*template.DueDate); err == nil {
			anchor = d
		}
	}

	for d := begin; !d.After(end); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		if existing[ds] || skips[ds] {
			continue
		}
		if template.DueDate != nil && ds < *template.DueDate {
			continue
		}
		if until != nil && ds > *until {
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
	row := s.queryRow(checklistSelect+`
WHERE series_id=? AND user_id=?
ORDER BY occurrence_date DESC LIMIT 1`, seriesID, userID)
	return s.scanChecklist(row)
}

func (s *Store) seriesOccurrenceDates(userID int64, seriesID string) (map[string]bool, error) {
	rows, err := s.query(`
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
	case models.RepeatMonthly:
		return matchesMonthDay(anchor.Day(), day)
	case models.RepeatWeekdays:
		if len(weekdays) == 0 {
			return matchesMonthDay(anchor.Day(), day)
		}
		for _, w := range weekdays {
			if matchesMonthDay(w, day) {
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
	_, err := s.exec(`
INSERT INTO checklists (
  id, user_id, title, due_date, due_time, series_id, template_id, occurrence_date,
  repeat_rule, repeat_weekdays, repeat_horizon, repeat_until,
  notify_enabled, notify_offsets, notify_tz,
  created_at, updated_at, workspace_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, template.Title, nullStr(template.DueDate), nil,
		nullStr(seriesID), nullStr(templateID), occDate,
		template.RepeatRule, encodeWeekdays(template.RepeatWeekdays), template.RepeatHorizon, nullStr(template.RepeatUntil),
		template.NotifyEnabled, encodeOffsets(template.NotifyOffsets), template.NotifyTZ,
		fmtTime(t), fmtTime(t), nullStr(template.WorkspaceID),
	)
	if err != nil {
		return err
	}
	for _, src := range items {
		key := src.TemplateItemKey
		if key == nil {
			k := uuid.NewString()
			key = &k
			_, _ = s.exec(`UPDATE checklist_items SET template_item_key=? WHERE id=?`, k, src.ID)
		}
		_, err := s.exec(`
INSERT INTO checklist_items (
  id, checklist_id, text, done, position, due_date, due_time, template_item_key, created_at, updated_at
) VALUES (?, ?, ?, FALSE, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), id, src.Text, src.Position,
			nil, nullStr(src.DueTime), nullStr(key),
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
	rows, err := s.query(checklistSelect + ` WHERE notify_enabled=TRUE`)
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
// itemID empty string means list-level (UNIQUE treats empty as a concrete key).
func (s *Store) TryLogNotification(userID int64, checklistID string, itemID *string, offsetKey, fireDate string) (bool, error) {
	itemVal := ""
	if itemID != nil {
		itemVal = *itemID
	}
	res, err := s.exec(`
INSERT INTO notification_log (id, user_id, checklist_id, item_id, offset_key, fire_date, sent_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (checklist_id, item_id, offset_key, fire_date) DO NOTHING`,
		uuid.NewString(), userID, checklistID, itemVal, offsetKey, fireDate, fmtTime(now()),
	)
	if err != nil {
		return false, err
	}
	aff, _ := res.RowsAffected()
	return aff > 0, nil
}

func (s *Store) ClearNotificationLog(checklistID string, itemID *string, offsetKey, fireDate string) {
	itemVal := ""
	if itemID != nil {
		itemVal = *itemID
	}
	_, _ = s.exec(`
DELETE FROM notification_log
WHERE checklist_id=? AND item_id=? AND offset_key=? AND fire_date=?`,
		checklistID, itemVal, offsetKey, fireDate)
}
