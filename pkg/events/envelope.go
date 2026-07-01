package events

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	TopicAuth   = "fiscus.auth.events"
	TopicUser   = "fiscus.user.events"
	TopicLedger = "fiscus.ledger.events"
	TopicBudget = "fiscus.budget.events"

	TypeUserRegistered     = "user.registered"
	TypeUserDeleted        = "user.deleted"
	TypeUserProfileUpdated = "user.profile_updated"

	TypeAccountCreated = "account.created"
	TypeAccountUpdated = "account.updated"
	TypeAccountDeleted = "account.deleted"

	TypeCategoryCreated = "category.created"
	TypeCategoryUpdated = "category.updated"
	TypeCategoryDeleted = "category.deleted"

	TypeTransactionCreated = "transaction.created"
	TypeTransactionUpdated = "transaction.updated"
	TypeTransactionDeleted = "transaction.deleted"

	TypeTransferCompleted = "transfer.completed"

	TypeBudgetCreated          = "budget.created"
	TypeBudgetUpdated          = "budget.updated"
	TypeBudgetThresholdReached = "budget.threshold_reached"
	TypeBudgetExceeded         = "budget.exceeded"

	TypeGoalCreated          = "goal.created"
	TypeGoalUpdated          = "goal.updated"
	TypeGoalMilestoneReached = "goal.milestone_reached"
	TypeGoalCompleted        = "goal.completed"
)

type Envelope struct {
	EventID        uuid.UUID       `json:"event_id"`
	EventType      string          `json:"event_type"`
	SchemaVersion  int             `json:"schema_version"`
	OccurredAt     time.Time       `json:"occurred_at"`
	Producer       string          `json:"producer"`
	CorrelationID  uuid.UUID       `json:"correlation_id"`
	UserID         uuid.UUID       `json:"user_id"`
	Payload        json.RawMessage `json:"payload"`
}

func NewEnvelope(eventType, producer string, userID, correlationID uuid.UUID, payload any) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}

	return Envelope{
		EventID:       uuid.New(),
		EventType:     eventType,
		SchemaVersion: 1,
		OccurredAt:    time.Now().UTC(),
		Producer:      producer,
		CorrelationID: correlationID,
		UserID:        userID,
		Payload:       raw,
	}, nil
}

type UserRegisteredPayload struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
}

type UserProfileUpdatedPayload struct {
	UserID          uuid.UUID `json:"user_id"`
	DisplayName     *string   `json:"display_name,omitempty"`
	DefaultCurrency *string   `json:"default_currency,omitempty"`
	Timezone        *string   `json:"timezone,omitempty"`
}

type AccountPayload struct {
	AccountID      uuid.UUID `json:"account_id"`
	UserID         uuid.UUID `json:"user_id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Currency       string    `json:"currency"`
	InitialBalance int64     `json:"initial_balance,omitempty"`
	IsArchived     bool      `json:"is_archived,omitempty"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

type CategoryPayload struct {
	CategoryID uuid.UUID  `json:"category_id"`
	UserID     uuid.UUID  `json:"user_id"`
	ParentID   *uuid.UUID `json:"parent_id"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Icon       *string    `json:"icon,omitempty"`
	Color      *string    `json:"color,omitempty"`
	IsSystem   bool       `json:"is_system,omitempty"`
}

type TransactionPayload struct {
	TransactionID     uuid.UUID  `json:"transaction_id"`
	UserID            uuid.UUID  `json:"user_id"`
	AccountID         uuid.UUID  `json:"account_id"`
	CategoryID        *uuid.UUID `json:"category_id"`
	Type              string     `json:"type"`
	Amount            int64      `json:"amount"`
	Currency          string     `json:"currency"`
	Description       *string    `json:"description,omitempty"`
	TransactionDate   string     `json:"transaction_date"`
	PreviousAmount     *int64     `json:"previous_amount,omitempty"`
	PreviousCategoryID *uuid.UUID `json:"previous_category_id,omitempty"`
	PreviousAccountID  *uuid.UUID `json:"previous_account_id,omitempty"`
	PreviousType       *string    `json:"previous_type,omitempty"`
}

type TransferPayload struct {
	TransferPairID    uuid.UUID `json:"transfer_pair_id"`
	UserID            uuid.UUID `json:"user_id"`
	FromAccountID     uuid.UUID `json:"from_account_id"`
	ToAccountID       uuid.UUID `json:"to_account_id"`
	Amount            int64     `json:"amount"`
	Currency          string    `json:"currency"`
	FromTransactionID uuid.UUID `json:"from_transaction_id"`
	ToTransactionID   uuid.UUID `json:"to_transaction_id"`
	TransactionDate   string    `json:"transaction_date"`
}

type BudgetPayload struct {
	BudgetID                uuid.UUID `json:"budget_id"`
	UserID                  uuid.UUID `json:"user_id"`
	CategoryID              uuid.UUID `json:"category_id"`
	Name                    string    `json:"name,omitempty"`
	AmountLimit             int64     `json:"amount_limit,omitempty"`
	Currency                string    `json:"currency,omitempty"`
	PeriodType              string    `json:"period_type,omitempty"`
	AlertThresholdPercent   int       `json:"alert_threshold_percent,omitempty"`
	IsActive                bool      `json:"is_active,omitempty"`
}

type BudgetAlertPayload struct {
	BudgetID          uuid.UUID `json:"budget_id"`
	UserID            uuid.UUID `json:"user_id"`
	CategoryID        uuid.UUID `json:"category_id"`
	PeriodStart       string    `json:"period_start"`
	PeriodEnd         string    `json:"period_end"`
	SpentAmount       int64     `json:"spent_amount"`
	LimitAmount       int64     `json:"limit_amount"`
	ThresholdPercent  int       `json:"threshold_percent,omitempty"`
}

type GoalPayload struct {
	GoalID                uuid.UUID `json:"goal_id"`
	UserID                uuid.UUID `json:"user_id"`
	AccountID             uuid.UUID `json:"account_id"`
	Name                  string    `json:"name,omitempty"`
	TargetAmount          int64     `json:"target_amount,omitempty"`
	SavedAmount           int64     `json:"saved_amount,omitempty"`
	Currency              string    `json:"currency,omitempty"`
	AlertThresholdPercent int       `json:"alert_threshold_percent,omitempty"`
	IsActive              bool      `json:"is_active,omitempty"`
}

type GoalAlertPayload struct {
	GoalID           uuid.UUID `json:"goal_id"`
	UserID           uuid.UUID `json:"user_id"`
	AccountID        uuid.UUID `json:"account_id"`
	Name             string    `json:"name"`
	TargetAmount     int64     `json:"target_amount"`
	SavedAmount      int64     `json:"saved_amount"`
	ThresholdPercent int       `json:"threshold_percent,omitempty"`
	Deadline         *string   `json:"deadline,omitempty"`
}
