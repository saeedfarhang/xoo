package models

import (
	"strings"
	"time"
)

// NormalizeApplyScope returns this | future | series. Empty uses def.
func NormalizeApplyScope(raw *string, def string) string {
	v := def
	if raw != nil && strings.TrimSpace(*raw) != "" {
		v = strings.ToLower(strings.TrimSpace(*raw))
	}
	switch v {
	case ScopeThis, ScopeFuture, ScopeSeries:
		return v
	default:
		if def == ScopeThis || def == ScopeFuture || def == ScopeSeries {
			return def
		}
		return ScopeThis
	}
}

type User struct {
	TelegramID    int64     `json:"telegram_id"`
	Username      string    `json:"username"` // Telegram @username
	FirstName     string    `json:"first_name"`
	LastSeen      time.Time `json:"last_seen"`
	LoginUsername *string   `json:"login_username,omitempty"`
	HasPassword   bool      `json:"has_password"`
}

type Note struct {
	ID          string    `json:"id"`
	UserID      int64     `json:"user_id"`
	WorkspaceID *string   `json:"workspace_id,omitempty"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Repeat rules: none | daily | weekly | monthly | weekdays (custom month days)
const (
	RepeatNone     = "none"
	RepeatDaily    = "daily"
	RepeatWeekly   = "weekly"
	RepeatMonthly  = "monthly"
	RepeatWeekdays = "weekdays"
)

// Apply scopes for repeating series mutations.
const (
	ScopeThis   = "this"
	ScopeFuture = "future"
	ScopeSeries = "series"
)

// Notify offset keys
const (
	NotifyAtDue = "at_due"
	Notify15m   = "15m"
	Notify1h    = "1h"
	Notify1d    = "1d"
)

type Checklist struct {
	ID             string          `json:"id"`
	UserID         int64           `json:"user_id"`
	WorkspaceID    *string         `json:"workspace_id,omitempty"`
	Title          string          `json:"title"`
	DueDate        *string         `json:"due_date,omitempty"`
	DueTime        *string         `json:"due_time,omitempty"`
	SeriesID       *string         `json:"series_id,omitempty"`
	TemplateID     *string         `json:"template_id,omitempty"`
	OccurrenceDate *string         `json:"occurrence_date,omitempty"`
	RepeatRule     string          `json:"repeat_rule"`
	RepeatWeekdays []int           `json:"repeat_weekdays,omitempty"`
	RepeatHorizon  int             `json:"repeat_horizon"`
	RepeatUntil    *string         `json:"repeat_until,omitempty"`
	NotifyEnabled  bool            `json:"notify_enabled"`
	NotifyOffsets  []string        `json:"notify_offsets,omitempty"`
	NotifyTZ       string          `json:"notify_tz"`
	Items          []ChecklistItem `json:"items,omitempty"`
	SkippedDates   []string        `json:"skipped_dates,omitempty"`
	SeriesMembers  []SeriesMember  `json:"series_members,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// SeriesMember is a sibling occurrence in a repeating series.
type SeriesMember struct {
	ID             string `json:"id"`
	OccurrenceDate string `json:"occurrence_date"`
}

type ChecklistItem struct {
	ID              string    `json:"id"`
	ChecklistID     string    `json:"checklist_id"`
	Text            string    `json:"text"`
	Done            bool      `json:"done"`
	Position        int       `json:"position"`
	DueDate         *string   `json:"due_date,omitempty"`
	DueTime         *string   `json:"due_time,omitempty"`
	TemplateItemKey *string   `json:"template_item_key,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ChecklistInput is used for create/update of checklist metadata.
type ChecklistInput struct {
	Title          string    `json:"title"`
	WorkspaceID    *string   `json:"workspace_id"`
	ClearWorkspace bool      `json:"clear_workspace"`
	DueDate        *string   `json:"due_date"`
	DueTime        *string   `json:"due_time"`
	RepeatRule     *string   `json:"repeat_rule"`
	RepeatWeekdays *[]int    `json:"repeat_weekdays"`
	RepeatHorizon  *int      `json:"repeat_horizon"`
	ClearDueDate   bool      `json:"clear_due_date"`
	ClearDueTime   bool      `json:"clear_due_time"`
	NotifyEnabled  *bool     `json:"notify_enabled"`
	NotifyOffsets  *[]string `json:"notify_offsets"`
	NotifyTZ       *string   `json:"notify_tz"`
	ApplyScope     *string   `json:"apply_scope"`
}

// ItemInput is used for create/update of checklist items.
type ItemInput struct {
	Text         *string `json:"text"`
	Done         *bool   `json:"done"`
	DueDate      *string `json:"due_date"`
	DueTime      *string `json:"due_time"`
	ClearDueDate bool    `json:"clear_due_date"`
	ClearDueTime bool    `json:"clear_due_time"`
	ApplyScope   *string `json:"apply_scope"`
}

// ReorderItemsInput sets the order of every item on a checklist.
type ReorderItemsInput struct {
	ItemIDs    []string `json:"item_ids"`
	ApplyScope *string  `json:"apply_scope"`
}

// NotifyCandidate is a checklist with items loaded for the reminder worker.
type NotifyCandidate struct {
	Checklist Checklist
}

type Workspace struct {
	ID        string    `json:"id"`
	UserID    int64     `json:"user_id"`
	ParentID  *string   `json:"parent_id,omitempty"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type GraphWorkspace struct {
	ID                  string    `json:"id"`
	Title               string    `json:"title"`
	ParentID            *string   `json:"parent_id,omitempty"`
	ChildWorkspaceCount int       `json:"child_workspace_count"`
	NoteCount           int       `json:"note_count"`
	ChecklistCount      int       `json:"checklist_count"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type GraphItem struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	UpdatedAt      time.Time `json:"updated_at"`
	SeriesID       *string   `json:"series_id,omitempty"`
	TemplateID     *string   `json:"template_id,omitempty"`
	OccurrenceDate *string   `json:"occurrence_date,omitempty"`
	DueDate        *string   `json:"due_date,omitempty"`
}

type GraphPayload struct {
	Current    *Workspace       `json:"current"`
	Parent     *Workspace       `json:"parent"`
	Workspaces []GraphWorkspace `json:"workspaces"`
	Notes      []GraphItem      `json:"notes"`
	Checklists []GraphItem      `json:"checklists"`
}
