package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/xooshe/xoo/api/internal/models"
)

var (
	ErrCycle         = errors.New("would create a cycle")
	ErrInvalidParent = errors.New("invalid parent")
)

func (s *Store) GetWorkspace(userID int64, id string) (*models.Workspace, error) {
	row := s.queryRow(`
SELECT id, user_id, parent_id, title, created_at, updated_at
FROM workspaces WHERE id=? AND user_id=?`, id, userID)
	return scanWorkspace(row)
}

func (s *Store) ListWorkspaces(userID int64) ([]models.Workspace, error) {
	rows, err := s.query(`
SELECT id, user_id, parent_id, title, created_at, updated_at
FROM workspaces WHERE user_id=? ORDER BY title ASC, created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Workspace
	for rows.Next() {
		w, err := scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	if out == nil {
		out = []models.Workspace{}
	}
	return out, rows.Err()
}

func (s *Store) CreateWorkspace(userID int64, title string, parentID *string) (*models.Workspace, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Workspace"
	}
	parentID = emptyToNil(parentID)
	if err := s.assertWorkspaceParent(userID, parentID); err != nil {
		return nil, err
	}
	t := now()
	w := &models.Workspace{
		ID:        uuid.NewString(),
		UserID:    userID,
		ParentID:  parentID,
		Title:     title,
		CreatedAt: t,
		UpdatedAt: t,
	}
	_, err := s.exec(`
INSERT INTO workspaces (id, user_id, parent_id, title, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		w.ID, w.UserID, nullStr(w.ParentID), w.Title, fmtTime(w.CreatedAt), fmtTime(w.UpdatedAt))
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (s *Store) UpdateWorkspace(userID int64, id string, title *string, parentID *string, setParent bool) (*models.Workspace, error) {
	w, err := s.GetWorkspace(userID, id)
	if err != nil {
		return nil, err
	}
	if title != nil {
		next := strings.TrimSpace(*title)
		if next == "" {
			next = "Workspace"
		}
		w.Title = next
	}
	if setParent {
		parentID = emptyToNil(parentID)
		if parentID != nil && *parentID == id {
			return nil, ErrCycle
		}
		if err := s.assertWorkspaceParent(userID, parentID); err != nil {
			return nil, err
		}
		cycle, err := s.wouldCycle(userID, id, parentID)
		if err != nil {
			return nil, err
		}
		if cycle {
			return nil, ErrCycle
		}
		w.ParentID = parentID
	}
	w.UpdatedAt = now()
	_, err = s.exec(`
UPDATE workspaces SET title=?, parent_id=?, updated_at=? WHERE id=? AND user_id=?`,
		w.Title, nullStr(w.ParentID), fmtTime(w.UpdatedAt), id, userID)
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (s *Store) DeleteWorkspace(userID int64, id string) error {
	w, err := s.GetWorkspace(userID, id)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	up := now()
	if _, err := txExec(tx, `
UPDATE workspaces SET parent_id=?, updated_at=? WHERE parent_id=? AND user_id=?`,
		nullStr(w.ParentID), fmtTime(up), id, userID); err != nil {
		return err
	}
	if _, err := txExec(tx, `
UPDATE notes SET workspace_id=? WHERE workspace_id=? AND user_id=?`,
		nullStr(w.ParentID), id, userID); err != nil {
		return err
	}
	if _, err := txExec(tx, `
UPDATE checklists SET workspace_id=? WHERE workspace_id=? AND user_id=?`,
		nullStr(w.ParentID), id, userID); err != nil {
		return err
	}
	res, err := txExec(tx, `DELETE FROM workspaces WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s *Store) GetGraph(userID int64, parentID *string) (*models.GraphPayload, error) {
	parentID = emptyToNil(parentID)
	_ = s.EnsureAllSeries(userID)
	out := &models.GraphPayload{
		Workspaces: []models.GraphWorkspace{},
		Notes:      []models.GraphItem{},
		Checklists: []models.GraphItem{},
	}
	if parentID != nil {
		cur, err := s.GetWorkspace(userID, *parentID)
		if err != nil {
			return nil, err
		}
		out.Current = cur
		if cur.ParentID != nil {
			p, err := s.GetWorkspace(userID, *cur.ParentID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			out.Parent = p
		}
	}

	const checklistCountSQL = `(SELECT COUNT(DISTINCT COALESCE(l.series_id, l.id)) FROM checklists l WHERE l.workspace_id=w.id AND l.user_id=w.user_id)`

	var err error
	var wsRows *sql.Rows
	if parentID == nil {
		wsRows, err = s.query(`
SELECT w.id, w.title, w.parent_id, w.updated_at,
  (SELECT COUNT(*) FROM workspaces c WHERE c.parent_id=w.id AND c.user_id=w.user_id),
  (SELECT COUNT(*) FROM notes n WHERE n.workspace_id=w.id AND n.user_id=w.user_id),
  `+checklistCountSQL+`
FROM workspaces w
WHERE w.user_id=? AND w.parent_id IS NULL
ORDER BY w.updated_at DESC`, userID)
	} else {
		wsRows, err = s.query(`
SELECT w.id, w.title, w.parent_id, w.updated_at,
  (SELECT COUNT(*) FROM workspaces c WHERE c.parent_id=w.id AND c.user_id=w.user_id),
  (SELECT COUNT(*) FROM notes n WHERE n.workspace_id=w.id AND n.user_id=w.user_id),
  `+checklistCountSQL+`
FROM workspaces w
WHERE w.user_id=? AND w.parent_id=?
ORDER BY w.updated_at DESC`, userID, *parentID)
	}
	if err != nil {
		return nil, err
	}
	for wsRows.Next() {
		var g models.GraphWorkspace
		var pid sql.NullString
		var uAt string
		if err := wsRows.Scan(&g.ID, &g.Title, &pid, &uAt, &g.ChildWorkspaceCount, &g.NoteCount, &g.ChecklistCount); err != nil {
			wsRows.Close()
			return nil, err
		}
		g.ParentID = scanNullStr(pid)
		g.UpdatedAt = parseTime(uAt)
		out.Workspaces = append(out.Workspaces, g)
	}
	if err := wsRows.Err(); err != nil {
		wsRows.Close()
		return nil, err
	}
	wsRows.Close()

	var noteRows *sql.Rows
	if parentID == nil {
		noteRows, err = s.query(`
SELECT id, title, updated_at FROM notes
WHERE user_id=? AND workspace_id IS NULL
ORDER BY updated_at DESC`, userID)
	} else {
		noteRows, err = s.query(`
SELECT id, title, updated_at FROM notes
WHERE user_id=? AND workspace_id=?
ORDER BY updated_at DESC`, userID, *parentID)
	}
	if err != nil {
		return nil, err
	}
	out.Notes, err = scanGraphItems(noteRows)
	if err != nil {
		return nil, err
	}

	today := todayDate()
	var listRows *sql.Rows
	if parentID == nil {
		listRows, err = s.query(graphChecklistSQL(`user_id=? AND workspace_id IS NULL`), userID, today, today)
	} else {
		listRows, err = s.query(graphChecklistSQL(`user_id=? AND workspace_id=?`), userID, *parentID, today, today)
	}
	if err != nil {
		return nil, err
	}
	out.Checklists, err = scanGraphChecklists(listRows)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func graphChecklistSQL(where string) string {
	return `
SELECT DISTINCT ON (COALESCE(series_id, id))
  id, title, updated_at, series_id, template_id, occurrence_date, due_date
FROM checklists
WHERE ` + where + `
ORDER BY COALESCE(series_id, id),
  CASE
    WHEN occurrence_date = ? THEN 0
    WHEN occurrence_date > ? THEN 1
    WHEN id = template_id THEN 2
    ELSE 3
  END,
  occurrence_date ASC NULLS LAST`
}

func (s *Store) SetNoteWorkspace(userID int64, id string, workspaceID *string) (*models.Note, error) {
	workspaceID = emptyToNil(workspaceID)
	if err := s.assertWorkspaceParent(userID, workspaceID); err != nil {
		return nil, err
	}
	res, err := s.exec(`
UPDATE notes SET workspace_id=?, updated_at=? WHERE id=? AND user_id=?`,
		nullStr(workspaceID), fmtTime(now()), id, userID)
	if err != nil {
		return nil, err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return nil, sql.ErrNoRows
	}
	return s.GetNote(userID, id)
}

func (s *Store) SetChecklistWorkspace(userID int64, id string, workspaceID *string) (*models.Checklist, error) {
	workspaceID = emptyToNil(workspaceID)
	if err := s.assertWorkspaceParent(userID, workspaceID); err != nil {
		return nil, err
	}
	c, err := s.GetChecklist(userID, id)
	if err != nil {
		return nil, err
	}
	if c.SeriesID != nil {
		_, err = s.exec(`
UPDATE checklists SET workspace_id=?, updated_at=? WHERE series_id=? AND user_id=?`,
			nullStr(workspaceID), fmtTime(now()), *c.SeriesID, userID)
	} else {
		_, err = s.exec(`
UPDATE checklists SET workspace_id=?, updated_at=? WHERE id=? AND user_id=?`,
			nullStr(workspaceID), fmtTime(now()), id, userID)
	}
	if err != nil {
		return nil, err
	}
	return s.GetChecklist(userID, id)
}

func (s *Store) assertWorkspaceParent(userID int64, parentID *string) error {
	if parentID == nil {
		return nil
	}
	_, err := s.GetWorkspace(userID, *parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidParent
	}
	return err
}

func (s *Store) wouldCycle(userID int64, id string, newParent *string) (bool, error) {
	if newParent == nil {
		return false, nil
	}
	cur := *newParent
	seen := map[string]bool{}
	for cur != "" {
		if cur == id {
			return true, nil
		}
		if seen[cur] {
			return true, nil
		}
		seen[cur] = true
		w, err := s.GetWorkspace(userID, cur)
		if err != nil {
			return false, err
		}
		if w.ParentID == nil {
			break
		}
		cur = *w.ParentID
	}
	return false, nil
}

func scanWorkspace(row interface {
	Scan(dest ...any) error
}) (*models.Workspace, error) {
	var w models.Workspace
	var parent sql.NullString
	var cAt, uAt string
	if err := row.Scan(&w.ID, &w.UserID, &parent, &w.Title, &cAt, &uAt); err != nil {
		return nil, err
	}
	w.ParentID = scanNullStr(parent)
	w.CreatedAt = parseTime(cAt)
	w.UpdatedAt = parseTime(uAt)
	return &w, nil
}

func scanGraphItems(rows *sql.Rows) ([]models.GraphItem, error) {
	defer rows.Close()
	var out []models.GraphItem
	for rows.Next() {
		var it models.GraphItem
		var uAt string
		if err := rows.Scan(&it.ID, &it.Title, &uAt); err != nil {
			return nil, err
		}
		it.UpdatedAt = parseTime(uAt)
		out = append(out, it)
	}
	if out == nil {
		out = []models.GraphItem{}
	}
	return out, rows.Err()
}

func scanGraphChecklists(rows *sql.Rows) ([]models.GraphItem, error) {
	defer rows.Close()
	var out []models.GraphItem
	for rows.Next() {
		var it models.GraphItem
		var uAt string
		var seriesID, templateID, occ, due sql.NullString
		if err := rows.Scan(&it.ID, &it.Title, &uAt, &seriesID, &templateID, &occ, &due); err != nil {
			return nil, err
		}
		it.UpdatedAt = parseTime(uAt)
		it.SeriesID = scanNullStr(seriesID)
		it.TemplateID = scanNullStr(templateID)
		it.OccurrenceDate = scanNullStr(occ)
		it.DueDate = scanNullStr(due)
		out = append(out, it)
	}
	if out == nil {
		out = []models.GraphItem{}
	}
	return out, rows.Err()
}

func emptyToNil(id *string) *string {
	if id == nil {
		return nil
	}
	v := strings.TrimSpace(*id)
	if v == "" {
		return nil
	}
	return &v
}
