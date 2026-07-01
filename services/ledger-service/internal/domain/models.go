package domain

import (
	"time"

	"github.com/google/uuid"
)

type AccountType string

const (
	AccountChecking   AccountType = "checking"
	AccountSavings    AccountType = "savings"
	AccountCredit     AccountType = "credit"
	AccountCash       AccountType = "cash"
	AccountInvestment AccountType = "investment"
)

type TransactionType string

const (
	TransactionExpense  TransactionType = "expense"
	TransactionIncome   TransactionType = "income"
	TransactionTransfer TransactionType = "transfer"
)

type CategoryType string

const (
	CategoryIncome  CategoryType = "income"
	CategoryExpense CategoryType = "expense"
)

type Account struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Name           string
	Type           AccountType
	Currency       string
	InitialBalance int64
	CurrentBalance int64
	IsArchived     bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Category struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ParentID  *uuid.UUID
	Name      string
	Type      CategoryType
	Icon      *string
	Color     *string
	IsSystem  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Transaction struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	AccountID       uuid.UUID
	CategoryID      *uuid.UUID
	Type            TransactionType
	Amount          int64
	Currency        string
	Description     *string
	Notes           *string
	TransactionDate time.Time
	TransferPairID  *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type TransactionFilter struct {
	AccountID *uuid.UUID
	From      *time.Time
	To        *time.Time
	Page      int
	Limit     int
}

type OutboxMessage struct {
	ID        uuid.UUID
	EventID   uuid.UUID
	EventType string
	Payload   []byte
}

type CreateAccountInput struct {
	Name           string
	Type           AccountType
	Currency       string
	InitialBalance int64
}

type UpdateAccountInput struct {
	Name       *string
	IsArchived *bool
}

type CreateCategoryInput struct {
	ParentID *uuid.UUID
	Name     string
	Type     CategoryType
	Icon     *string
	Color    *string
}

type UpdateCategoryInput struct {
	Name  *string
	Icon  *string
	Color *string
}

type CreateTransactionInput struct {
	AccountID       uuid.UUID
	CategoryID      *uuid.UUID
	Type            TransactionType
	Amount          int64
	Description     *string
	Notes           *string
	TransactionDate time.Time
}

type UpdateTransactionInput struct {
	AccountID       *uuid.UUID
	CategoryID      *uuid.UUID
	Type            *TransactionType
	Amount          *int64
	Description     *string
	Notes           *string
	TransactionDate *time.Time
}

type CreateTransferInput struct {
	FromAccountID   uuid.UUID
	ToAccountID     uuid.UUID
	Amount          int64
	Description     *string
	TransactionDate time.Time
}
