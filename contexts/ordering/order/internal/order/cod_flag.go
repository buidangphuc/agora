package order

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

var (
	ErrInvalidCodFlagCursor = errors.New("invalid page cursor")
	errNoCodFlags           = errors.New("order service: seller flags are not configured")
)

func WithCodFlags(repo store.CodFlagRepository) OrderServiceOption {
	return func(s *OrderService) { s.codFlags = repo }
}

func (s *OrderService) ListCodFlags(ctx context.Context, status, cursor string, pageSize int) ([]store.SellerCodFlag, string, int64, error) {
	if s.codFlags == nil {
		return nil, "", 0, errNoCodFlags
	}
	after, err := decodeCodFlagCursor(cursor)
	if err != nil {
		return nil, "", 0, err
	}
	flags, total, err := s.codFlags.ListCodFlags(ctx, status, after, pageSize+1)
	if err != nil {
		return nil, "", 0, err
	}
	var next string
	if len(flags) > pageSize {
		flags = flags[:pageSize]
		next = encodeCodFlagCursor(flags[pageSize-1])
	}
	return flags, next, total, nil
}

func (s *OrderService) GetCodFlag(ctx context.Context, id string) (store.SellerCodFlag, error) {
	if s.codFlags == nil {
		return store.SellerCodFlag{}, errNoCodFlags
	}
	return s.codFlags.GetCodFlag(ctx, id)
}

func (s *OrderService) ResolveCodFlag(ctx context.Context, id, outcome, note, resolver string) (store.SellerCodFlag, error) {
	if s.codFlags == nil {
		return store.SellerCodFlag{}, errNoCodFlags
	}
	return s.codFlags.ResolveCodFlag(ctx, id, outcome, note, resolver)
}

func encodeCodFlagCursor(f store.SellerCodFlag) string {
	return base64.RawURLEncoding.EncodeToString([]byte(f.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + f.ID))
}

func decodeCodFlagCursor(cursor string) (store.CodFlagCursor, error) {
	if cursor == "" {
		return store.CodFlagCursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return store.CodFlagCursor{}, ErrInvalidCodFlagCursor
	}
	at, id, ok := strings.Cut(string(raw), "|")
	createdAt, err := time.Parse(time.RFC3339Nano, at)
	if !ok || id == "" || err != nil {
		return store.CodFlagCursor{}, ErrInvalidCodFlagCursor
	}
	return store.CodFlagCursor{CreatedAt: createdAt, ID: id}, nil
}
