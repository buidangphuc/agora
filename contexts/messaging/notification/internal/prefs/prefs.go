package prefs

import (
	"context"
	"errors"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/alerts"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

var (
	ErrNilPrefs       = errors.New("prefs payload is required")
	ErrMoneyMandatory = errors.New("notices about money cannot be switched off")
)

type Repository interface {
	Get(ctx context.Context, userID string) (*notificationv1.NotificationPrefs, error)
	Upsert(ctx context.Context, userID string, p *notificationv1.NotificationPrefs) (*notificationv1.NotificationPrefs, error)
}

var defaultEnabledTypes = []notificationv1.NotificationType{
	notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER,
	notificationv1.NotificationType_NOTIFICATION_TYPE_PROMOTION,
	notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM,
	notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT,
	notificationv1.NotificationType_NOTIFICATION_TYPE_PRICE_DROP,
	notificationv1.NotificationType_NOTIFICATION_TYPE_BACK_IN_STOCK,
}

func DefaultPrefs() *notificationv1.NotificationPrefs {
	te := make(map[string]bool, len(defaultEnabledTypes))
	for _, t := range defaultEnabledTypes {
		te[t.String()] = true
	}
	return &notificationv1.NotificationPrefs{TypeEnabled: te}
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Get(ctx context.Context, userID string) (*notificationv1.NotificationPrefs, error) {
	if userID == "" {
		return nil, alerts.ErrEmptyUser
	}
	prefs, err := s.repo.Get(ctx, userID)
	if errors.Is(err, store.ErrPrefsNotFound) {
		return DefaultPrefs(), nil
	}
	if err != nil {
		return nil, err
	}
	return prefs, nil
}

func (s *Service) Update(ctx context.Context, userID string, prefs *notificationv1.NotificationPrefs) (*notificationv1.NotificationPrefs, error) {
	if userID == "" {
		return nil, alerts.ErrEmptyUser
	}
	if prefs == nil {
		return nil, ErrNilPrefs
	}
	if prefs.TypeEnabled == nil {
		prefs.TypeEnabled = map[string]bool{}
	}
	money := notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY.String()
	if on, ok := prefs.TypeEnabled[money]; ok && !on {
		return nil, ErrMoneyMandatory
	}
	delete(prefs.TypeEnabled, money)
	return s.repo.Upsert(ctx, userID, prefs)
}
