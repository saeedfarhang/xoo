package db

import (
	"path/filepath"
	"testing"

	"github.com/xooshe/xoo/api/internal/models"
)

func TestRepeatMaterializeAndForwardSync(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.UpsertUser(models.User{TelegramID: 1, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}

	rule := models.RepeatDaily
	today := todayDate()
	list, err := s.CreateChecklist(1, models.ChecklistInput{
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

	all, err := s.ListChecklists(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("expected materialized copies, got %d", len(all))
	}

	text := "Vitamin D"
	item, err := s.AddItem(1, list.ID, models.ItemInput{Text: &text})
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
		all, _ = s.ListChecklists(1)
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

	laterFull, err := s.GetChecklist(1, later.ID)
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
	_, err = s.UpdateItem(1, list.ID, item.ID, models.ItemInput{Text: &newText})
	if err != nil {
		t.Fatal(err)
	}
	laterFull, err = s.GetChecklist(1, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if laterFull.Items[0].Text != newText {
		t.Fatalf("forward rename failed: %q", laterFull.Items[0].Text)
	}

	// done on source should not sync
	done := true
	_, err = s.UpdateItem(1, list.ID, item.ID, models.ItemInput{Done: &done})
	if err != nil {
		t.Fatal(err)
	}
	laterFull, err = s.GetChecklist(1, later.ID)
	if err != nil {
		t.Fatal(err)
	}
	if laterFull.Items[0].Done {
		t.Fatal("done must not forward-sync")
	}
}
