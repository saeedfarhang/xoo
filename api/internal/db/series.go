package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/xooshe/xoo/api/internal/models"
)

func (s *Store) attachSeriesInfo(userID int64, c *models.Checklist) error {
	if c.SeriesID == nil {
		return nil
	}
	skips, err := s.listSeriesSkipSlice(userID, *c.SeriesID)
	if err != nil {
		return err
	}
	c.SkippedDates = filterSkipWindow(skips)
	members, err := s.listSeriesMembers(userID, *c.SeriesID)
	if err != nil {
		return err
	}
	c.SeriesMembers = members
	return nil
}

func (s *Store) listSeriesMembers(userID int64, seriesID string) ([]models.SeriesMember, error) {
	from := addDays(todayDate(), -7)
	rows, err := s.query(`
SELECT id, occurrence_date FROM checklists
WHERE series_id=? AND user_id=? AND occurrence_date IS NOT NULL
  AND occurrence_date >= ?
ORDER BY occurrence_date ASC
LIMIT 120`, seriesID, userID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.SeriesMember
	for rows.Next() {
		var m models.SeriesMember
		var occ sql.NullString
		if err := rows.Scan(&m.ID, &occ); err != nil {
			return nil, err
		}
		if occ.Valid {
			m.OccurrenceDate = occ.String
		}
		out = append(out, m)
	}
	if out == nil {
		out = []models.SeriesMember{}
	}
	return out, rows.Err()
}

func (s *Store) seriesSkipDates(userID int64, seriesID string) (map[string]bool, error) {
	rows, err := s.query(`
SELECT skip_date FROM series_skips WHERE series_id=? AND user_id=?`, seriesID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

func (s *Store) listSeriesSkipSlice(userID int64, seriesID string) ([]string, error) {
	m, err := s.seriesSkipDates(userID, seriesID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(m))
	for d := range m {
		out = append(out, d)
	}
	return out, nil
}

func filterSkipWindow(dates []string) []string {
	from := addDays(todayDate(), -7)
	to := addDays(todayDate(), 400)
	var out []string
	for _, d := range dates {
		if d >= from && d <= to {
			out = append(out, d)
		}
	}
	return out
}

func (s *Store) addSeriesSkip(userID int64, seriesID, date string) error {
	_, err := s.exec(`
INSERT INTO series_skips (series_id, user_id, skip_date)
VALUES (?, ?, ?)
ON CONFLICT (series_id, skip_date) DO NOTHING`, seriesID, userID, date)
	return err
}

func (s *Store) removeSeriesSkip(userID int64, seriesID, date string) error {
	_, err := s.exec(`
DELETE FROM series_skips WHERE series_id=? AND user_id=? AND skip_date=?`,
		seriesID, userID, date)
	return err
}

func (s *Store) clearSeriesSkips(userID int64, seriesID string) error {
	_, err := s.exec(`DELETE FROM series_skips WHERE series_id=? AND user_id=?`, seriesID, userID)
	return err
}

func (s *Store) clearSeriesSkipsFrom(userID int64, seriesID, fromDate string) error {
	_, err := s.exec(`
DELETE FROM series_skips WHERE series_id=? AND user_id=? AND skip_date>=?`,
		seriesID, userID, fromDate)
	return err
}

func dayBefore(ds string) (string, error) {
	d, err := parseDate(ds)
	if err != nil {
		return "", err
	}
	return d.AddDate(0, 0, -1).Format("2006-01-02"), nil
}

func addDays(ds string, n int) string {
	d, err := parseDate(ds)
	if err != nil {
		return ds
	}
	return d.AddDate(0, 0, n).Format("2006-01-02")
}

func (s *Store) deleteChecklistRows(userID int64, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	deleted := 0
	for _, id := range ids {
		if _, err := txExec(tx, `DELETE FROM checklist_items WHERE checklist_id=?`, id); err != nil {
			return 0, err
		}
		res, err := txExec(tx, `DELETE FROM checklists WHERE id=? AND user_id=?`, id, userID)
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

func (s *Store) seriesIDsMatching(userID int64, seriesID, occ, op string) ([]string, error) {
	q := `SELECT id FROM checklists WHERE series_id=? AND user_id=?`
	args := []any{seriesID, userID}
	switch op {
	case ">=":
		q += ` AND occurrence_date >= ?`
		args = append(args, occ)
	case ">":
		q += ` AND occurrence_date > ?`
		args = append(args, occ)
	}
	rows, err := s.query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) pruneSeriesMismatches(userID int64, source *models.Checklist, scope string) error {
	if source.SeriesID == nil {
		return nil
	}
	rows, err := s.query(`
SELECT id, occurrence_date FROM checklists
WHERE series_id=? AND user_id=? AND occurrence_date IS NOT NULL`,
		*source.SeriesID, userID)
	if err != nil {
		return err
	}
	defer rows.Close()

	anchor := todayDate()
	if source.DueDate != nil {
		anchor = *source.DueDate
	} else if source.OccurrenceDate != nil {
		anchor = *source.OccurrenceDate
	}
	anchorDay, err := parseDate(anchor)
	if err != nil {
		return err
	}

	from := ""
	if scope != models.ScopeSeries && source.OccurrenceDate != nil {
		from = *source.OccurrenceDate
	}

	var drop []string
	for rows.Next() {
		var id string
		var occ sql.NullString
		if err := rows.Scan(&id, &occ); err != nil {
			return err
		}
		if id == source.ID || !occ.Valid {
			continue
		}
		if from != "" && occ.String < from {
			continue
		}
		if source.RepeatUntil != nil && occ.String > *source.RepeatUntil {
			drop = append(drop, id)
			continue
		}
		day, err := parseDate(occ.String)
		if err != nil {
			continue
		}
		if !matchesRepeat(source.RepeatRule, source.RepeatWeekdays, anchorDay, day) {
			drop = append(drop, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.deleteChecklistRows(userID, drop)
	return err
}

func (s *Store) deleteOneScoped(userID int64, id, scope string) (int, error) {
	row := s.queryRow(checklistSelect+` WHERE id=? AND user_id=?`, id, userID)
	c, err := s.scanChecklist(row)
	if err != nil {
		return 0, err
	}
	if c.SeriesID == nil || c.OccurrenceDate == nil {
		return s.deleteChecklistRows(userID, []string{id})
	}
	seriesID := *c.SeriesID
	occ := *c.OccurrenceDate

	switch scope {
	case models.ScopeSeries:
		ids, err := s.seriesIDsMatching(userID, seriesID, "", "")
		if err != nil {
			return 0, err
		}
		n, err := s.deleteChecklistRows(userID, ids)
		if err != nil {
			return 0, err
		}
		_ = s.clearSeriesSkips(userID, seriesID)
		return n, nil
	case models.ScopeFuture:
		ids, err := s.seriesIDsMatching(userID, seriesID, occ, ">=")
		if err != nil {
			return 0, err
		}
		n, err := s.deleteChecklistRows(userID, ids)
		if err != nil {
			return 0, err
		}
		until, err := dayBefore(occ)
		if err != nil {
			return n, err
		}
		_, err = s.exec(`
UPDATE checklists SET repeat_rule=?, repeat_until=?, updated_at=?
WHERE series_id=? AND user_id=?`,
			models.RepeatNone, until, fmtTime(now()), seriesID, userID)
		if err != nil {
			return n, err
		}
		_ = s.clearSeriesSkipsFrom(userID, seriesID, occ)
		return n, nil
	default:
		if err := s.addSeriesSkip(userID, seriesID, occ); err != nil {
			return 0, err
		}
		return s.deleteChecklistRows(userID, []string{id})
	}
}

func (s *Store) stopRepeat(userID int64, c *models.Checklist, scope string) error {
	if c.SeriesID == nil {
		return nil
	}
	seriesID := *c.SeriesID
	occ := todayDate()
	if c.OccurrenceDate != nil {
		occ = *c.OccurrenceDate
	}

	if scope == models.ScopeSeries {
		ids, err := s.seriesIDsMatching(userID, seriesID, "", "")
		if err != nil {
			return err
		}
		var drop []string
		for _, id := range ids {
			if id != c.ID {
				drop = append(drop, id)
			}
		}
		if _, err := s.deleteChecklistRows(userID, drop); err != nil {
			return err
		}
		_ = s.clearSeriesSkips(userID, seriesID)
		_, err = s.exec(`
UPDATE checklists SET
  series_id=NULL, template_id=NULL, repeat_rule=?, repeat_until=NULL, updated_at=?
WHERE id=? AND user_id=?`,
			models.RepeatNone, fmtTime(now()), c.ID, userID)
		return err
	}

	ids, err := s.seriesIDsMatching(userID, seriesID, occ, ">")
	if err != nil {
		return err
	}
	if _, err := s.deleteChecklistRows(userID, ids); err != nil {
		return err
	}
	_, err = s.exec(`
UPDATE checklists SET
  title=?, due_date=?, due_time=NULL,
  repeat_rule=?, repeat_until=?,
  notify_enabled=?, notify_offsets=?, notify_tz=?,
  updated_at=?
WHERE series_id=? AND user_id=?`,
		c.Title, nullStr(c.DueDate),
		models.RepeatNone, occ,
		c.NotifyEnabled, encodeOffsets(c.NotifyOffsets), c.NotifyTZ,
		fmtTime(now()), seriesID, userID)
	if err != nil {
		return err
	}
	_ = s.clearSeriesSkipsFrom(userID, seriesID, addDays(occ, 1))
	return nil
}

func (s *Store) RestoreSeriesDay(userID int64, id, date string) (*models.Checklist, error) {
	c, err := s.GetChecklist(userID, id)
	if err != nil {
		return nil, err
	}
	if c.SeriesID == nil {
		return nil, fmt.Errorf("not a repeating series")
	}
	ds := strings.TrimSpace(date)
	if len(ds) >= 10 {
		ds = ds[:10]
	}
	if ds == "" {
		return nil, fmt.Errorf("date required")
	}
	if _, err := parseDate(ds); err != nil {
		return nil, fmt.Errorf("invalid date")
	}
	if err := s.removeSeriesSkip(userID, *c.SeriesID, ds); err != nil {
		return nil, err
	}
	if c.RepeatUntil != nil && ds > *c.RepeatUntil {
		_, _ = s.exec(`
UPDATE checklists SET repeat_until=NULL, updated_at=?
WHERE series_id=? AND user_id=?`, fmtTime(now()), *c.SeriesID, userID)
	}
	if err := s.MaterializeSeries(userID, *c.SeriesID); err != nil {
		return nil, err
	}
	row := s.queryRow(checklistSelect+`
WHERE series_id=? AND user_id=? AND occurrence_date=?`, *c.SeriesID, userID, ds)
	created, err := s.scanChecklist(row)
	if err != nil {
		items, ierr := s.listItems(c.ID)
		if ierr != nil {
			return nil, err
		}
		if ierr := s.insertOccurrence(userID, c, items, ds); ierr != nil {
			return nil, ierr
		}
		row = s.queryRow(checklistSelect+`
WHERE series_id=? AND user_id=? AND occurrence_date=?`, *c.SeriesID, userID, ds)
		created, err = s.scanChecklist(row)
		if err != nil {
			return nil, err
		}
	}
	return s.GetChecklist(userID, created.ID)
}
