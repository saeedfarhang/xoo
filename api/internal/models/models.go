package models

import "time"

type User struct {
	TelegramID int64     `json:"telegram_id"`
	Username   string    `json:"username"`
	FirstName  string    `json:"first_name"`
	LastSeen   time.Time `json:"last_seen"`
}

type Note struct {
	ID        string    `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Repeat rules: none | daily | weekly | weekdays
const (
	RepeatNone     = "none"
	RepeatDaily    = "daily"
	RepeatWeekly   = "weekly"
	RepeatWeekdays = "weekdays"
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
	Title          string          `json:"title"`
	DueDate        *string         `json:"due_date,omitempty"`
	DueTime        *string         `json:"due_time,omitempty"`
	SeriesID       *string         `json:"series_id,omitempty"`
	TemplateID     *string         `json:"template_id,omitempty"`
	OccurrenceDate *string         `json:"occurrence_date,omitempty"`
	RepeatRule     string          `json:"repeat_rule"`
	RepeatWeekdays []int           `json:"repeat_weekdays,omitempty"`
	RepeatHorizon  int             `json:"repeat_horizon"`
	NotifyEnabled  bool            `json:"notify_enabled"`
	NotifyOffsets  []string        `json:"notify_offsets,omitempty"`
	NotifyTZ       string          `json:"notify_tz"`
	Items          []ChecklistItem `json:"items,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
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
}

// ItemInput is used for create/update of checklist items.
type ItemInput struct {
	Text         *string `json:"text"`
	Done         *bool   `json:"done"`
	DueDate      *string `json:"due_date"`
	DueTime      *string `json:"due_time"`
	ClearDueDate bool    `json:"clear_due_date"`
	ClearDueTime bool    `json:"clear_due_time"`
}

// NotifyCandidate is a checklist with items loaded for the reminder worker.
type NotifyCandidate struct {
	Checklist Checklist
}
