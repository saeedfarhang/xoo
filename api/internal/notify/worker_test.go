package notify

import (
	"testing"
	"time"

	"github.com/xooshe/xoo/api/internal/models"
)

func TestInFireWindow(t *testing.T) {
	fire := time.Date(2026, 8, 15, 19, 0, 0, 0, time.UTC)
	if inFireWindow(fire, fire.Add(-time.Second), catchupWindow) {
		t.Fatal("should not fire before due")
	}
	if !inFireWindow(fire, fire, catchupWindow) {
		t.Fatal("should fire at due")
	}
	if !inFireWindow(fire, fire.Add(5*time.Minute), catchupWindow) {
		t.Fatal("should catch up within window")
	}
	if inFireWindow(fire, fire.Add(catchupWindow), catchupWindow) {
		t.Fatal("should not fire after catch-up window")
	}
}

func TestDueInstantTehran(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Skip(err)
	}
	hm := "19:00"
	got, ok := dueInstant("2026-08-15", &hm, loc)
	if !ok {
		t.Fatal("parse")
	}
	if got.Location().String() != "Asia/Tehran" {
		t.Fatalf("loc %s", got.Location())
	}
	if got.Hour() != 19 {
		t.Fatalf("hour %d", got.Hour())
	}
}

func TestOffsetDuration(t *testing.T) {
	d, ok := offsetDuration(models.Notify15m)
	if !ok || d != 15*time.Minute {
		t.Fatalf("got %v %v", d, ok)
	}
	d, ok = offsetDuration("5m")
	if !ok || d != 5*time.Minute {
		t.Fatalf("5m got %v %v", d, ok)
	}
	d, ok = offsetDuration("20m")
	if !ok || d != 20*time.Minute {
		t.Fatalf("20m got %v %v", d, ok)
	}
	if _, ok := offsetDuration("nope"); ok {
		t.Fatal("unknown offset")
	}
}
