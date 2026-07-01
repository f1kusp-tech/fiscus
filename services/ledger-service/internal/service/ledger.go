package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/services/ledger-service/internal/domain"
	"github.com/fiscus/fiscus/services/ledger-service/internal/repository"
	"github.com/google/uuid"
)

type LedgerService struct {
	store *repository.Store
}

func NewLedgerService(store *repository.Store) *LedgerService {
	return &LedgerService{store: store}
}

func (s *LedgerService) CreateAccount(ctx context.Context, userID uuid.UUID, input domain.CreateAccountInput, correlationID uuid.UUID) (*domain.Account, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if input.InitialBalance < 0 {
		return nil, fmt.Errorf("initial_balance must be non-negative")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		return nil, fmt.Errorf("currency must be ISO 4217 code")
	}
	if !isValidAccountType(input.Type) {
		return nil, fmt.Errorf("invalid account type")
	}

	now := time.Now().UTC()
	account := &domain.Account{
		ID:             uuid.New(),
		UserID:         userID,
		Name:           name,
		Type:           input.Type,
		Currency:       currency,
		InitialBalance: input.InitialBalance,
		CurrentBalance: input.InitialBalance,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.store.CreateAccount(ctx, account, correlationID); err != nil {
		return nil, err
	}
	return account, nil
}

func (s *LedgerService) ListAccounts(ctx context.Context, userID uuid.UUID) ([]domain.Account, error) {
	return s.store.ListAccounts(ctx, userID)
}

func (s *LedgerService) GetAccount(ctx context.Context, userID, accountID uuid.UUID) (*domain.Account, error) {
	return s.store.GetAccount(ctx, userID, accountID)
}

func (s *LedgerService) UpdateAccount(ctx context.Context, userID, accountID uuid.UUID, input domain.UpdateAccountInput, correlationID uuid.UUID) (*domain.Account, error) {
	if input.Name != nil && strings.TrimSpace(*input.Name) == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}
	return s.store.UpdateAccount(ctx, userID, accountID, input, correlationID)
}

func (s *LedgerService) DeleteAccount(ctx context.Context, userID, accountID uuid.UUID, correlationID uuid.UUID) error {
	return s.store.DeleteAccount(ctx, userID, accountID, correlationID)
}

func (s *LedgerService) CreateCategory(ctx context.Context, userID uuid.UUID, input domain.CreateCategoryInput, correlationID uuid.UUID) (*domain.Category, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if !isValidCategoryType(input.Type) {
		return nil, fmt.Errorf("invalid category type")
	}

	if input.ParentID != nil {
		parent, err := s.store.GetCategory(ctx, userID, *input.ParentID)
		if err != nil {
			return nil, err
		}
		if parent.Type != input.Type {
			return nil, fmt.Errorf("%w: parent category type mismatch", domain.ErrBusinessRule)
		}
	}

	now := time.Now().UTC()
	category := &domain.Category{
		ID:        uuid.New(),
		UserID:    userID,
		ParentID:  input.ParentID,
		Name:      name,
		Type:      input.Type,
		Icon:      input.Icon,
		Color:     input.Color,
		IsSystem:  false,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.store.CreateCategory(ctx, category, correlationID); err != nil {
		return nil, err
	}
	return category, nil
}

func (s *LedgerService) ListCategories(ctx context.Context, userID uuid.UUID) ([]domain.Category, error) {
	categories, err := s.store.ListCategories(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(categories) == 0 {
		if err := s.SeedDefaultCategories(ctx, userID); err != nil {
			return nil, err
		}
		return s.store.ListCategories(ctx, userID)
	}
	return categories, nil
}

func (s *LedgerService) GetCategory(ctx context.Context, userID, categoryID uuid.UUID) (*domain.Category, error) {
	return s.store.GetCategory(ctx, userID, categoryID)
}

func (s *LedgerService) UpdateCategory(ctx context.Context, userID, categoryID uuid.UUID, input domain.UpdateCategoryInput, correlationID uuid.UUID) (*domain.Category, error) {
	if input.Name != nil && strings.TrimSpace(*input.Name) == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}
	return s.store.UpdateCategory(ctx, userID, categoryID, input, correlationID)
}

func (s *LedgerService) DeleteCategory(ctx context.Context, userID, categoryID uuid.UUID, correlationID uuid.UUID) error {
	return s.store.DeleteCategory(ctx, userID, categoryID, correlationID)
}

func (s *LedgerService) CreateTransaction(ctx context.Context, userID uuid.UUID, input domain.CreateTransactionInput, correlationID uuid.UUID) (*domain.Transaction, error) {
	if input.Amount <= 0 {
		return nil, fmt.Errorf("amount must be positive")
	}
	if input.Type == domain.TransactionTransfer {
		return nil, fmt.Errorf("%w: use transfers endpoint", domain.ErrBusinessRule)
	}

	account, err := s.store.GetAccount(ctx, userID, input.AccountID)
	if err != nil {
		return nil, err
	}

	currency := account.Currency
	if input.CategoryID != nil {
		category, err := s.store.GetCategory(ctx, userID, *input.CategoryID)
		if err != nil {
			return nil, err
		}
		if !categoryMatchesTransaction(category.Type, input.Type) {
			return nil, fmt.Errorf("%w: category type mismatch", domain.ErrBusinessRule)
		}
	} else if input.Type != domain.TransactionTransfer {
		return nil, fmt.Errorf("category_id is required")
	}

	now := time.Now().UTC()
	tx := &domain.Transaction{
		ID:              uuid.New(),
		UserID:          userID,
		AccountID:       input.AccountID,
		CategoryID:      input.CategoryID,
		Type:            input.Type,
		Amount:          input.Amount,
		Currency:        currency,
		Description:     input.Description,
		Notes:           input.Notes,
		TransactionDate: input.TransactionDate,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.store.CreateTransaction(ctx, tx, correlationID); err != nil {
		return nil, err
	}
	return tx, nil
}

func (s *LedgerService) ListTransactions(ctx context.Context, userID uuid.UUID, filter domain.TransactionFilter) ([]domain.Transaction, int, error) {
	return s.store.ListTransactions(ctx, userID, filter)
}

func (s *LedgerService) GetTransaction(ctx context.Context, userID, transactionID uuid.UUID) (*domain.Transaction, error) {
	return s.store.GetTransaction(ctx, userID, transactionID)
}

func (s *LedgerService) UpdateTransaction(ctx context.Context, userID, transactionID uuid.UUID, input domain.UpdateTransactionInput, correlationID uuid.UUID) (*domain.Transaction, error) {
	current, err := s.store.GetTransaction(ctx, userID, transactionID)
	if err != nil {
		return nil, err
	}
	if current.TransferPairID != nil {
		return nil, fmt.Errorf("%w: transfer transactions cannot be modified", domain.ErrBusinessRule)
	}

	updated := *current

	if input.AccountID != nil {
		if _, err := s.store.GetAccount(ctx, userID, *input.AccountID); err != nil {
			return nil, err
		}
		updated.AccountID = *input.AccountID
	}
	if input.Type != nil {
		if *input.Type == domain.TransactionTransfer {
			return nil, fmt.Errorf("%w: invalid transaction type", domain.ErrBusinessRule)
		}
		updated.Type = *input.Type
	}
	if input.Amount != nil {
		if *input.Amount <= 0 {
			return nil, fmt.Errorf("amount must be positive")
		}
		updated.Amount = *input.Amount
	}
	if input.CategoryID != nil {
		updated.CategoryID = input.CategoryID
	}
	if input.Description != nil {
		updated.Description = input.Description
	}
	if input.Notes != nil {
		updated.Notes = input.Notes
	}
	if input.TransactionDate != nil {
		updated.TransactionDate = *input.TransactionDate
	}

	if updated.CategoryID != nil {
		category, err := s.store.GetCategory(ctx, userID, *updated.CategoryID)
		if err != nil {
			return nil, err
		}
		if !categoryMatchesTransaction(category.Type, updated.Type) {
			return nil, fmt.Errorf("%w: category type mismatch", domain.ErrBusinessRule)
		}
	}

	account, err := s.store.GetAccount(ctx, userID, updated.AccountID)
	if err != nil {
		return nil, err
	}
	updated.Currency = account.Currency

	if err := s.store.UpdateTransaction(ctx, userID, transactionID, &updated, current, correlationID); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *LedgerService) DeleteTransaction(ctx context.Context, userID, transactionID uuid.UUID, correlationID uuid.UUID) error {
	current, err := s.store.GetTransaction(ctx, userID, transactionID)
	if err != nil {
		return err
	}
	if current.TransferPairID != nil {
		return fmt.Errorf("%w: transfer transactions cannot be deleted individually", domain.ErrBusinessRule)
	}
	return s.store.DeleteTransaction(ctx, userID, transactionID, correlationID)
}

func (s *LedgerService) CreateTransfer(ctx context.Context, userID uuid.UUID, input domain.CreateTransferInput, correlationID uuid.UUID) (*domain.Transaction, *domain.Transaction, error) {
	if input.Amount <= 0 {
		return nil, nil, fmt.Errorf("amount must be positive")
	}
	if input.FromAccountID == input.ToAccountID {
		return nil, nil, fmt.Errorf("%w: accounts must differ", domain.ErrBusinessRule)
	}

	fromAccount, err := s.store.GetAccount(ctx, userID, input.FromAccountID)
	if err != nil {
		return nil, nil, err
	}
	toAccount, err := s.store.GetAccount(ctx, userID, input.ToAccountID)
	if err != nil {
		return nil, nil, err
	}
	if fromAccount.Currency != toAccount.Currency {
		return nil, nil, fmt.Errorf("%w: accounts must share currency", domain.ErrBusinessRule)
	}

	now := time.Now().UTC()
	pairID := uuid.New()

	fromTx := &domain.Transaction{
		ID:              uuid.New(),
		UserID:          userID,
		AccountID:       input.FromAccountID,
		Type:            domain.TransactionTransfer,
		Amount:          input.Amount,
		Currency:        fromAccount.Currency,
		Description:     input.Description,
		TransactionDate: input.TransactionDate,
		TransferPairID:  &pairID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	toTx := &domain.Transaction{
		ID:              uuid.New(),
		UserID:          userID,
		AccountID:       input.ToAccountID,
		Type:            domain.TransactionTransfer,
		Amount:          input.Amount,
		Currency:        toAccount.Currency,
		Description:     input.Description,
		TransactionDate: input.TransactionDate,
		TransferPairID:  &pairID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.store.CreateTransfer(ctx, fromTx, toTx, pairID, correlationID); err != nil {
		return nil, nil, err
	}
	return fromTx, toTx, nil
}

func (s *LedgerService) SeedDefaultCategories(ctx context.Context, userID uuid.UUID) error {
	return s.store.SeedDefaultCategories(ctx, userID)
}

func isValidAccountType(t domain.AccountType) bool {
	switch t {
	case domain.AccountChecking, domain.AccountSavings, domain.AccountCredit, domain.AccountCash, domain.AccountInvestment:
		return true
	default:
		return false
	}
}

func isValidCategoryType(t domain.CategoryType) bool {
	return t == domain.CategoryIncome || t == domain.CategoryExpense
}

func categoryMatchesTransaction(categoryType domain.CategoryType, txType domain.TransactionType) bool {
	if txType == domain.TransactionIncome {
		return categoryType == domain.CategoryIncome
	}
	if txType == domain.TransactionExpense {
		return categoryType == domain.CategoryExpense
	}
	return true
}
