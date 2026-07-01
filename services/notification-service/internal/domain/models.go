package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("not found")

type NotificationType string

const (
	TypeWelcome          NotificationType = "welcome"
	TypeBudgetThreshold  NotificationType = "budget_threshold"
	TypeBudgetExceeded   NotificationType = "budget_exceeded"
	TypeGoalMilestone    NotificationType = "goal_milestone"
	TypeGoalCompleted    NotificationType = "goal_completed"
)

type Notification struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Type      NotificationType
	Title     string
	Body      string
	Metadata  []byte
	IsRead    bool
	CreatedAt time.Time
	ReadAt    *time.Time
}

type Preferences struct {
	UserID         uuid.UUID
	InAppEnabled   bool
	EmailEnabled   bool
	BudgetAlerts   bool
	WeeklySummary  bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type PreferencesUpdate struct {
	InAppEnabled  *bool
	EmailEnabled  *bool
	BudgetAlerts  *bool
	WeeklySummary *bool
}

type ListFilter struct {
	Page  int
	Limit int
}
