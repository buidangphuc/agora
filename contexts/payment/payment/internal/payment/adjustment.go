package payment

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

var ErrCorrectionsNotConfigured = errors.New("correction store not configured")

const (
	adjustmentCursor = "a"
	debtCursor       = "d"
	itemCursor       = "i"
)

func WithCorrections(c store.CorrectionStore) Option {
	return func(s *Service) { s.corrections = c }
}

func (s *Service) TargetExists(ctx context.Context, in store.AdjustmentAsked) (bool, error) {
	if s.corrections == nil {
		return false, ErrCorrectionsNotConfigured
	}
	return s.corrections.TargetExists(ctx, in)
}

func (s *Service) CreateAdjustment(ctx context.Context, in store.AdjustmentAsked) (store.AdjustmentResult, error) {
	if s.corrections == nil {
		return store.AdjustmentResult{}, ErrCorrectionsNotConfigured
	}
	return s.corrections.CreateAdjustment(ctx, in)
}

func (s *Service) ListAdjustments(ctx context.Context, sellerID, cursor string, size int) ([]store.Adjustment, string, int64, error) {
	if s.corrections == nil {
		return nil, "", 0, ErrCorrectionsNotConfigured
	}
	after, err := decodePosition(adjustmentCursor, cursor)
	if err != nil {
		return nil, "", 0, err
	}
	rows, total, err := s.corrections.ListAdjustments(ctx, sellerID, after, size+1)
	if err != nil {
		return nil, "", 0, err
	}
	var next string
	if len(rows) > size {
		rows = rows[:size]
		next = encodePosition(adjustmentCursor, rows[size-1].CreatedAt, rows[size-1].ID)
	}
	return rows, next, total, nil
}

func (s *Service) ListOpenDebts(ctx context.Context, cursor string, size int) ([]store.OpenDebt, string, int64, error) {
	if s.corrections == nil {
		return nil, "", 0, ErrCorrectionsNotConfigured
	}
	after, err := decodePosition(debtCursor, cursor)
	if err != nil {
		return nil, "", 0, err
	}
	rows, total, err := s.corrections.ListOpenDebts(ctx, after, size+1)
	if err != nil {
		return nil, "", 0, err
	}
	var next string
	if len(rows) > size {
		rows = rows[:size]
		next = encodePosition(debtCursor, rows[size-1].OpenedAt, rows[size-1].ID)
	}
	return rows, next, total, nil
}

func (s *Service) ListOpenItems(ctx context.Context, f store.ItemFilter, cursor string, size int) ([]store.OpenItem, string, int64, error) {
	if s.corrections == nil {
		return nil, "", 0, ErrCorrectionsNotConfigured
	}
	after, err := decodePosition(itemCursor, cursor)
	if err != nil {
		return nil, "", 0, err
	}
	rows, total, err := s.corrections.ListOpenItems(ctx, f, after, size+1)
	if err != nil {
		return nil, "", 0, err
	}
	var next string
	if len(rows) > size {
		rows = rows[:size]
		last := rows[size-1]
		next = encodePosition(itemCursor, last.FirstSeen, last.Rule+"/"+last.ID)
	}
	return rows, next, total, nil
}

// OpenDebtOf finds no debt when no correction store is wired.
func (s *Service) OpenDebtOf(ctx context.Context, sellerID string) (store.SellerDebt, bool, error) {
	if s.corrections == nil {
		return store.SellerDebt{}, false, nil
	}
	return s.corrections.OpenDebtOf(ctx, sellerID)
}

func encodePosition(list string, at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(list + ":" + strconv.FormatInt(at.UnixNano(), 10) + ":" + id))
}

func decodePosition(list, cursor string) (store.ListPosition, error) {
	if cursor == "" {
		return store.ListPosition{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return store.ListPosition{}, ErrInvalidPageToken
	}
	parts := strings.SplitN(string(raw), ":", 3)
	if len(parts) != 3 || parts[0] != list || parts[2] == "" {
		return store.ListPosition{}, ErrInvalidPageToken
	}
	nanos, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return store.ListPosition{}, ErrInvalidPageToken
	}
	return store.ListPosition{At: time.Unix(0, nanos).UTC(), ID: parts[2]}, nil
}
