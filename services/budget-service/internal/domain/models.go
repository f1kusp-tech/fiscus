package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrBusinessRule = errors.New("business rule violation")
)

type PeriodType string

const (
	PeriodWeekly  PeriodType = "weekly"
	PeriodMonthly PeriodType = "monthly"
	PeriodYearly  PeriodType = "yearly"
)

type PeriodStatus string

const (
	PeriodActive   PeriodStatus = "active"
	PeriodExceeded PeriodStatus = "exceeded"
	PeriodClosed   PeriodStatus = "closed"
)

type Budget struct {
	ID                    uuid.UUID
	UserID                uuid.UUID
	CategoryID            uuid.UUID
	Name                  string
	AmountLimit           int64
	Currency              string
	PeriodType            PeriodType
	StartDate             time.Time
	AlertThresholdPercent int
	IsActive              bool
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type BudgetPeriod struct {
	ID          uuid.UUID
	BudgetID    uuid.UUID
	PeriodStart time.Time
	PeriodEnd   time.Time
	SpentAmount int64
	LimitAmount int64
	Status      PeriodStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type OutboxMessage struct {
	ID        uuid.UUID
	EventID   uuid.UUID
	EventType string
	Payload   []byte
}

type CreateBudgetInput struct {
	CategoryID            uuid.UUID
	Name                  string
	AmountLimit           int64
	Currency              string
	PeriodType            PeriodType
	StartDate             time.Time
	AlertThresholdPercent int
}

type UpdateBudgetInput struct {
	Name                  *string
	AmountLimit           *int64
	AlertThresholdPercent *int
	IsActive              *bool
}

type CurrentBudgetView struct {
	Budget   Budget
	Period   BudgetPeriod
	Remaining int64
}

type SavingsGoal struct {
	ID                    uuid.UUID
	UserID                uuid.UUID
	AccountID             uuid.UUID
	Name                  string
	TargetAmount          int64
	SavedAmount           int64
	Currency              string
	StartDate             time.Time
	Deadline              *time.Time
	AlertThresholdPercent int
	IsActive              bool
	IsCompleted           bool
	CompletedAt           *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type CreateGoalInput struct {
	AccountID             uuid.UUID
	Name                  string
	TargetAmount          int64
	InitialSavedAmount    int64
	Currency              string
	StartDate             time.Time
	Deadline              *time.Time
	AlertThresholdPercent int
}

type UpdateGoalInput struct {
	Name                  *string
	TargetAmount          *int64
	Deadline              *time.Time
	ClearDeadline         bool
	AlertThresholdPercent *int
	IsActive              *bool
}

type CurrentGoalView struct {
	Goal      SavingsGoal
	Remaining int64
	Percent   int
}

func PeriodBounds(periodType PeriodType, date time.Time) (time.Time, time.Time) {
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

	switch periodType {
	case PeriodWeekly:
		weekday := int(date.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := date.AddDate(0, 0, -(weekday - 1))
		return start, start.AddDate(0, 0, 6)
	case PeriodYearly:
		start := time.Date(date.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(date.Year(), 12, 31, 0, 0, 0, 0, time.UTC)
		return start, end
	default:
		start := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		return start, end
	}
}
