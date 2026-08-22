package db

import (
	"errors"
	"testing"
	"time"

	"github.com/xooshe/xoo/api/internal/models"
)

func TestWorkspaceNestGraphMoveDelete(t *testing.T) {
	s := openTestStore(t)
	truncateAll(t, s)

	uid := time.Now().UnixNano()
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}

	root, err := s.CreateWorkspace(uid, "Home", nil)
	if err != nil {
		t.Fatal(err)
	}
	house := "House"
	renamed, err := s.UpdateWorkspace(uid, root.ID, &house, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Title != "House" {
		t.Fatalf("rename: %q", renamed.Title)
	}
	child, err := s.CreateWorkspace(uid, "Kitchen", &root.ID)
	if err != nil {
		t.Fatal(err)
	}
	grand, err := s.CreateWorkspace(uid, "Recipes", &child.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.UpdateWorkspace(uid, root.ID, nil, &grand.ID, true); !errors.Is(err, ErrCycle) {
		t.Fatalf("expected cycle, got %v", err)
	}
	if _, err := s.UpdateWorkspace(uid, child.ID, nil, &child.ID, true); !errors.Is(err, ErrCycle) {
		t.Fatalf("expected self cycle, got %v", err)
	}

	note, err := s.CreateNote(uid, "Loose", "body", nil)
	if err != nil {
		t.Fatal(err)
	}
	if note.WorkspaceID != nil {
		t.Fatal("expected unfiled note")
	}
	inChild, err := s.CreateNote(uid, "Soup", "", &child.ID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateChecklist(uid, models.ChecklistInput{Title: "Shop", WorkspaceID: &child.ID})
	if err != nil {
		t.Fatal(err)
	}

	rootGraph, err := s.GetGraph(uid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rootGraph.Current != nil {
		t.Fatal("root graph has no current")
	}
	if len(rootGraph.Workspaces) != 1 || rootGraph.Workspaces[0].ID != root.ID {
		t.Fatalf("root workspaces: %+v", rootGraph.Workspaces)
	}
	if len(rootGraph.Notes) != 1 || rootGraph.Notes[0].ID != note.ID {
		t.Fatalf("root notes: %+v", rootGraph.Notes)
	}
	if len(rootGraph.Checklists) != 0 {
		t.Fatalf("root lists: %+v", rootGraph.Checklists)
	}

	childGraph, err := s.GetGraph(uid, &child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if childGraph.Current == nil || childGraph.Current.ID != child.ID {
		t.Fatal("current")
	}
	if childGraph.Parent == nil || childGraph.Parent.ID != root.ID {
		t.Fatal("parent")
	}
	if len(childGraph.Workspaces) != 1 || childGraph.Workspaces[0].ID != grand.ID {
		t.Fatalf("child workspaces %+v", childGraph.Workspaces)
	}
	if len(childGraph.Notes) != 1 || childGraph.Notes[0].ID != inChild.ID {
		t.Fatalf("child notes %+v", childGraph.Notes)
	}
	if len(childGraph.Checklists) != 1 || childGraph.Checklists[0].ID != list.ID {
		t.Fatalf("child lists %+v", childGraph.Checklists)
	}

	moved, err := s.SetNoteWorkspace(uid, note.ID, &child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.WorkspaceID == nil || *moved.WorkspaceID != child.ID {
		t.Fatal("move note")
	}
	unfiled, err := s.SetNoteWorkspace(uid, note.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if unfiled.WorkspaceID != nil {
		t.Fatal("unfile")
	}

	if err := s.DeleteWorkspace(uid, child.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetWorkspace(uid, child.ID); err == nil {
		t.Fatal("child should be gone")
	}
	grand2, err := s.GetWorkspace(uid, grand.ID)
	if err != nil {
		t.Fatal(err)
	}
	if grand2.ParentID == nil || *grand2.ParentID != root.ID {
		t.Fatalf("grandparent reparent: %+v", grand2.ParentID)
	}
	inChild2, err := s.GetNote(uid, inChild.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inChild2.WorkspaceID == nil || *inChild2.WorkspaceID != root.ID {
		t.Fatalf("note reparent: %+v", inChild2.WorkspaceID)
	}
	list2, err := s.GetChecklist(uid, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if list2.WorkspaceID == nil || *list2.WorkspaceID != root.ID {
		t.Fatalf("list reparent: %+v", list2.WorkspaceID)
	}

	bogus := "missing"
	if _, err := s.CreateWorkspace(uid, "X", &bogus); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("expected invalid parent, got %v", err)
	}
}

func TestGraphCollapsesRepeatingChecklists(t *testing.T) {
	s := openTestStore(t)
	truncateAll(t, s)

	uid := time.Now().UnixNano()
	if err := s.UpsertUser(models.User{TelegramID: uid, FirstName: "Dev"}); err != nil {
		t.Fatal(err)
	}
	home, err := s.CreateWorkspace(uid, "Home", nil)
	if err != nil {
		t.Fatal(err)
	}

	rule := models.RepeatDaily
	today := todayDate()
	list, err := s.CreateChecklist(uid, models.ChecklistInput{
		Title:       "Pills",
		DueDate:     &today,
		RepeatRule:  &rule,
		WorkspaceID: &home.ID,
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

	root, err := s.GetGraph(uid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Workspaces) != 1 || root.Workspaces[0].ChecklistCount != 1 {
		t.Fatalf("series should count as one list: %+v", root.Workspaces)
	}

	g, err := s.GetGraph(uid, &home.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Checklists) != 1 {
		t.Fatalf("expected one series dot, got %d", len(g.Checklists))
	}
	got := g.Checklists[0]
	var todayID string
	for i := range all {
		if all[i].OccurrenceDate != nil && *all[i].OccurrenceDate == today {
			todayID = all[i].ID
			break
		}
	}
	if todayID == "" {
		t.Fatal("missing today's occurrence in series")
	}
	if got.ID != todayID {
		t.Fatalf("graph picked %s, want today %s", got.ID, todayID)
	}
	if got.OccurrenceDate == nil || *got.OccurrenceDate != today {
		t.Fatalf("expected today's occurrence, got %+v", got)
	}

	other := (int(time.Now().UTC().Weekday()) + 1) % 7
	delta := 1
	due := time.Now().UTC().AddDate(0, 0, delta).Format("2006-01-02")
	weekly := models.RepeatWeekly
	weekdays := []int{other}
	horizon := 14
	solo, err := s.CreateChecklist(uid, models.ChecklistInput{
		Title:          "Gym",
		DueDate:        &due,
		RepeatRule:     &weekly,
		RepeatWeekdays: &weekdays,
		RepeatHorizon:  &horizon,
	})
	if err != nil {
		t.Fatal(err)
	}
	root2, err := s.GetGraph(uid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(root2.Checklists) != 1 {
		t.Fatalf("unfiled weekly should be one dot, got %d", len(root2.Checklists))
	}
	wdot := root2.Checklists[0]
	if wdot.SeriesID == nil || *wdot.SeriesID != *solo.SeriesID {
		t.Fatalf("weekly series: %+v", wdot)
	}
	if wdot.OccurrenceDate != nil && *wdot.OccurrenceDate == today {
		t.Fatal("weekly off-day should not pick today")
	}
}
