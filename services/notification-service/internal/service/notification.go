package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/notification-service/internal/config"
	"github.com/fiscus/fiscus/services/notification-service/internal/domain"
	"github.com/fiscus/fiscus/services/notification-service/internal/email"
	"github.com/fiscus/fiscus/services/notification-service/internal/repository"
	"github.com/google/uuid"
)

type NotificationService struct {
	store  *repository.Store
	email  *email.Sender
	cfg    config.Config
}

func NewNotificationService(store *repository.Store, cfg config.Config) *NotificationService {
	return &NotificationService{
		store: store,
		email: email.NewSender(cfg),
		cfg:   cfg,
	}
}

func (s *NotificationService) List(ctx context.Context, userID uuid.UUID, filter domain.ListFilter) ([]domain.Notification, int, error) {
	return s.store.ListNotifications(ctx, userID, filter)
}

func (s *NotificationService) MarkRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	return s.store.MarkRead(ctx, userID, notificationID)
}

func (s *NotificationService) GetPreferences(ctx context.Context, userID uuid.UUID) (*domain.Preferences, error) {
	return s.store.GetPreferences(ctx, userID)
}

func (s *NotificationService) UpdatePreferences(ctx context.Context, userID uuid.UUID, update domain.PreferencesUpdate) (*domain.Preferences, error) {
	return s.store.UpdatePreferences(ctx, userID, update)
}

func (s *NotificationService) HandleUserRegistered(ctx context.Context, payload events.UserRegisteredPayload) error {
	if err := s.store.EnsurePreferences(ctx, payload.UserID); err != nil {
		return err
	}

	prefs, err := s.store.GetPreferences(ctx, payload.UserID)
	if err != nil {
		return err
	}

	n := &domain.Notification{
		ID:        uuid.New(),
		UserID:    payload.UserID,
		Type:      domain.TypeWelcome,
		Title:     "Добро пожаловать в Fiscus",
		Body:      fmt.Sprintf("Привет, %s! Аккаунт готов — начинайте вести учёт финансов.", payload.Email),
		CreatedAt: time.Now().UTC(),
	}

	if !prefs.InAppEnabled {
		return nil
	}

	if err := s.store.CreateNotification(ctx, n); err != nil {
		return err
	}

	if prefs.EmailEnabled {
		s.trySendEmail(ctx, n, payload.Email)
	}
	return nil
}

func (s *NotificationService) HandleBudgetAlert(ctx context.Context, alert events.BudgetAlertPayload, exceeded bool) error {
	prefs, err := s.store.GetPreferences(ctx, alert.UserID)
	if err != nil {
		return err
	}
	if !prefs.BudgetAlerts {
		return nil
	}

	var nType domain.NotificationType
	var title, body string

	spent := formatMoney(alert.SpentAmount)
	limit := formatMoney(alert.LimitAmount)

	if exceeded {
		nType = domain.TypeBudgetExceeded
		title = "Бюджет превышен"
		body = fmt.Sprintf("Лимит бюджета превышен: потрачено %s из %s за период %s – %s.", spent, limit, alert.PeriodStart, alert.PeriodEnd)
	} else {
		nType = domain.TypeBudgetThreshold
		title = fmt.Sprintf("Бюджет: %d%%", alert.ThresholdPercent)
		body = fmt.Sprintf("Потрачено %s из %s (%d%%) за период %s – %s.", spent, limit, alert.ThresholdPercent, alert.PeriodStart, alert.PeriodEnd)
	}

	meta, _ := json.Marshal(alert)
	n := &domain.Notification{
		ID:        uuid.New(),
		UserID:    alert.UserID,
		Type:      nType,
		Title:     title,
		Body:      body,
		Metadata:  meta,
		CreatedAt: time.Now().UTC(),
	}

	if prefs.InAppEnabled {
		if err := s.store.CreateNotification(ctx, n); err != nil {
			return err
		}
	}

	if prefs.EmailEnabled && s.cfg.SMTPEnabled() {
		s.trySendEmail(ctx, n, "")
	}
	return nil
}

func (s *NotificationService) HandleGoalAlert(ctx context.Context, alert events.GoalAlertPayload, completed bool) error {
	prefs, err := s.store.GetPreferences(ctx, alert.UserID)
	if err != nil {
		return err
	}
	if !prefs.BudgetAlerts {
		return nil
	}

	var nType domain.NotificationType
	var title, body string

	saved := formatMoney(alert.SavedAmount)
	target := formatMoney(alert.TargetAmount)

	if completed {
		nType = domain.TypeGoalCompleted
		title = "Цель достигнута!"
		body = fmt.Sprintf("«%s»: накоплено %s из %s. Поздравляем!", alert.Name, saved, target)
	} else {
		nType = domain.TypeGoalMilestone
		title = fmt.Sprintf("Цель: %d%%", alert.ThresholdPercent)
		body = fmt.Sprintf("«%s»: накоплено %s из %s (%d%%).", alert.Name, saved, target, alert.ThresholdPercent)
	}

	meta, _ := json.Marshal(alert)
	n := &domain.Notification{
		ID:        uuid.New(),
		UserID:    alert.UserID,
		Type:      nType,
		Title:     title,
		Body:      body,
		Metadata:  meta,
		CreatedAt: time.Now().UTC(),
	}

	if prefs.InAppEnabled {
		if err := s.store.CreateNotification(ctx, n); err != nil {
			return err
		}
	}

	if prefs.EmailEnabled && s.cfg.SMTPEnabled() {
		s.trySendEmail(ctx, n, "")
	}
	return nil
}

func (s *NotificationService) trySendEmail(ctx context.Context, n *domain.Notification, to string) {
	if to == "" {
		return
	}
	err := s.email.Send(to, n.Title, n.Body)
	status := "sent"
	var errMsg *string
	if err != nil {
		status = "failed"
		msg := err.Error()
		errMsg = &msg
	}
	_ = s.store.CreateDeliveryLog(ctx, n.ID, n.UserID, "email", status, errMsg)
}

func formatMoney(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	rubles := minor / 100
	kopecks := minor % 100
	return fmt.Sprintf("%s%d,%02d ₽", sign, rubles, kopecks)
}
