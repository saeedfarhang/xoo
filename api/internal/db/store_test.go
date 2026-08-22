package db

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/xooshe/xoo/api/internal/models"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run Postgres store tests")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func truncateAll(t *testing.T, s *Store) {
	t.Helper()
	for _, table := range []string{
		"notification_log",
		"series_skips",
		"checklist_items",
		"checklists",
		"notes",
		"users",
	} {
		if _, err := s.exec(fmt.Sprintf("TRUNCATE TABLE %s CASCADE", table)); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
}

func TestRepeatMaterializeAndForwardSync(t *testing.T) {
	s := openTestStore(t)
	truncateAll(t, s)

	uid := time.Now().UnixNano()
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}

	rule := models.RepeatDaily
	today := todayDate()
	list, err := s.CreateChecklist(uid, models.ChecklistInput{
		Title:      "Pills",
		DueDate:    &today,
		RepeatRule: &rule,
	})
	if err != nil {
		t.Fatal(err)
	}
	if list.SeriesID == nil {
		t.Fatal("expected series_id")
	}

	all, err := s.ListChecklists(uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("expected materialized copies, got %d", len(all))
	}

	text := "Vitamin D"
	future := models.ScopeFuture
	item, err := s.AddItem(uid, list.ID, models.ItemInput{Text: &text, ApplyScope: &future})
	if err != nil {
		t.Fatal(err)
	}
	if item.TemplateItemKey == nil {
		t.Fatal("expected template_item_key")
	}

	// Find a later occurrence
	var later *models.Checklist
	for i := range all {
		c := all[i]
		if c.ID != list.ID && c.OccurrenceDate != nil && list.OccurrenceDate != nil &&
			*c.OccurrenceDate > *list.OccurrenceDate {
			later = &c
			break
		}
	}
	if later == nil {
		// reload after materialize
		all, _ = s.ListChecklists(uid)
		for i := range all {
			c := all[i]
			if c.ID != list.ID && c.OccurrenceDate != nil && list.OccurrenceDate != nil &&
				*c.OccurrenceDate > *list.OccurrenceDate {
				later = &c
				break
			}
		}
	}
	if later == nil {
		t.Fatal("expected a later occurrence")
	}

	laterFull, err := s.GetChecklist(uid, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(laterFull.Items) != 1 || laterFull.Items[0].Text != "Vitamin D" {
		t.Fatalf("forward add failed: %+v", laterFull.Items)
	}
	if laterFull.Items[0].Done {
		t.Fatal("later item should start unchecked")
	}

	newText := "Vitamin D 2000IU"
	_, err = s.UpdateItem(uid, list.ID, item.ID, models.ItemInput{Text: &newText, ApplyScope: &future})
	if err != nil {
		t.Fatal(err)
	}
	laterFull, err = s.GetChecklist(uid, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if laterFull.Items[0].Text != newText {
		t.Fatalf("forward rename failed: %q", laterFull.Items[0].Text)
	}

	// done on source should not sync
	done := true
	_, err = s.UpdateItem(uid, list.ID, item.ID, models.ItemInput{Done: &done})
	if err != nil {
		t.Fatal(err)
	}
	laterFull, err = s.GetChecklist(uid, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if laterFull.Items[0].Done {
		t.Fatal("done must not forward-sync")
	}
}

func TestSeriesSkipDeleteAndScopedItems(t *testing.T) {
	s := openTestStore(t)
	truncateAll(t, s)

	uid := time.Now().UnixNano()
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}

	rule := models.RepeatDaily
	today := todayDate()
	list, err := s.CreateChecklist(uid, models.ChecklistInput{
		Title:      "Pills",
		RepeatRule: &rule,
	})
	if err != nil {
		t.Fatal(err)
	}
	if list.SeriesID == nil || list.OccurrenceDate == nil {
		t.Fatal("expected series")
	}

	all, err := s.ListChecklists(uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("expected copies, got %d", len(all))
	}
	before := len(all)

	if err := s.DeleteChecklistScoped(uid, list.ID, models.ScopeThis); err != nil {
		t.Fatal(err)
	}
	after, err := s.ListChecklists(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range after {
		if c.OccurrenceDate != nil && *c.OccurrenceDate == today {
			t.Fatal("skipped today rematerialized")
		}
	}
	if len(after) != before-1 {
		t.Fatalf("want %d lists after skip, got %d", before-1, len(after))
	}

	// Recreate series for remaining tests
	truncateAll(t, s)
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}
	list, err = s.CreateChecklist(uid, models.ChecklistInput{Title: "Pills", RepeatRule: &rule})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteChecklistScoped(uid, list.ID, models.ScopeSeries); err != nil {
		t.Fatal(err)
	}
	all, err = s.ListChecklists(uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("series delete left %d lists", len(all))
	}

	list, err = s.CreateChecklist(uid, models.ChecklistInput{Title: "Pills", RepeatRule: &rule})
	if err != nil {
		t.Fatal(err)
	}
	thisScope := models.ScopeThis
	text := "Only today"
	_, err = s.AddItem(uid, list.ID, models.ItemInput{Text: &text, ApplyScope: &thisScope})
	if err != nil {
		t.Fatal(err)
	}
	all, err = s.ListChecklists(uid)
	if err != nil {
		t.Fatal(err)
	}
	var later *models.Checklist
	for i := range all {
		c := all[i]
		if c.ID != list.ID && c.OccurrenceDate != nil && list.OccurrenceDate != nil &&
			*c.OccurrenceDate > *list.OccurrenceDate {
			later = &c
			break
		}
	}
	if later == nil {
		t.Fatal("expected later occurrence")
	}
	laterFull, err := s.GetChecklist(uid, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(laterFull.Items) != 0 {
		t.Fatalf("this-scope add leaked: %+v", laterFull.Items)
	}
	src, err := s.GetChecklist(uid, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Items) != 1 {
		t.Fatalf("source should have the item, got %d", len(src.Items))
	}

	future := models.ScopeFuture
	more := "Milk"
	_, err = s.AddItem(uid, list.ID, models.ItemInput{Text: &more, ApplyScope: &future})
	if err != nil {
		t.Fatal(err)
	}
	laterFull, err = s.GetChecklist(uid, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(laterFull.Items) != 1 || laterFull.Items[0].Text != "Milk" {
		t.Fatalf("future add failed: %+v", laterFull.Items)
	}
}

func TestMatchesRepeatMonthlyAndCustomDays(t *testing.T) {
	jan31 := time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)
	feb28 := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)
	mar31 := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	if !matchesRepeat(models.RepeatMonthly, nil, jan31, feb28) {
		t.Fatal("monthly 31 should land on Feb 28")
	}
	if !matchesRepeat(models.RepeatMonthly, nil, jan31, mar31) {
		t.Fatal("monthly 31 should match Mar 31")
	}
	if matchesRepeat(models.RepeatMonthly, nil, jan31, time.Date(2026, 2, 27, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("monthly should not match Feb 27")
	}
	if !matchesRepeat(models.RepeatWeekdays, []int{1, 15}, jan31, time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("custom should match the 1st")
	}
	if matchesRepeat(models.RepeatWeekdays, []int{1, 15}, jan31, time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("custom should not match the 2nd")
	}
}

func TestUntilFromStart(t *testing.T) {
	u := untilFromStart("2026-01-01", 30)
	if u == nil || *u != "2026-01-30" {
		t.Fatalf("30-day duration from Jan 1: got %v", u)
	}
	if got := clampHorizon(0); got != 30 {
		t.Fatalf("default horizon %d", got)
	}
	if got := clampHorizon(999); got != 366 {
		t.Fatalf("max horizon %d", got)
	}
}

func TestNormalizeOffsetsLeadMinutes(t *testing.T) {
	got := normalizeOffsets([]string{"at_due", "10m", "7m", "1h", "20m"})
	want := []string{"at_due", "1h", "20m"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if len(normalizeOffsets([]string{"15m"})) != 1 || normalizeOffsets([]string{"15m"})[0] != "15m" {
		t.Fatalf("15m should round-trip, got %v", normalizeOffsets([]string{"15m"}))
	}
}

func TestReorderItems(t *testing.T) {
	s := openTestStore(t)
	truncateAll(t, s)

	uid := time.Now().UnixNano()
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateChecklist(uid, models.ChecklistInput{Title: "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	var added []models.ChecklistItem
	for _, text := range []string{"Milk", "Bread", "Eggs"} {
		txt := text
		it, err := s.AddItem(uid, list.ID, models.ItemInput{Text: &txt})
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, *it)
	}

	ids := []string{added[2].ID, added[0].ID, added[1].ID}
	ordered, err := s.ReorderItems(uid, list.ID, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 3 || ordered[0].Text != "Eggs" || ordered[1].Text != "Milk" || ordered[2].Text != "Bread" {
		t.Fatalf("unexpected order: %+v", ordered)
	}
	got, err := s.GetChecklist(uid, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 3 || got.Items[0].Text != "Eggs" || got.Items[1].Text != "Milk" || got.Items[2].Text != "Bread" {
		t.Fatalf("reload order: %+v", got.Items)
	}
	if _, err := s.ReorderItems(uid, list.ID, []string{added[0].ID}, nil); err == nil {
		t.Fatal("expected incomplete item_ids to fail")
	}
}
