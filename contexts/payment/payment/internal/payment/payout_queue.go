package payment

import (
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type QueuedPayout struct {
	Payout        store.PayoutRequest
	SellerBalance int64
	CanComplete   bool
}

func (s *Service) ListPayouts(ctx context.Context, status store.PayoutStatus, cursor string, pageSize int) ([]QueuedPayout, string, int64, error) {
	after, err := decodePayoutCursor(cursor)
	if err != nil {
		return nil, "", 0, err
	}
	payouts, total, err := s.walletRepo.ListPayoutsByStatus(ctx, status, after, pageSize+1)
	if err != nil {
		return nil, "", 0, err
	}
	var next string
	if len(payouts) > pageSize {
		payouts = payouts[:pageSize]
		next = encodePayoutCursor(payouts[pageSize-1])
	}
	if len(payouts) == 0 {
		return nil, "", total, nil
	}
	sellers := make([]string, 0, len(payouts))
	for _, p := range payouts {
		sellers = append(sellers, p.SellerID)
	}
	slices.Sort(sellers)
	funds, err := s.ledgerRepo.SellerFunds(ctx, slices.Compact(sellers), store.Holdback{Window: s.holdWindow, Now: s.now()})
	if err != nil {
		return nil, "", 0, err
	}
	rows := make([]QueuedPayout, 0, len(payouts))
	for _, p := range payouts {
		f := funds[p.SellerID]
		rows = append(rows, QueuedPayout{
			Payout:        p,
			SellerBalance: f.Balance,
			CanComplete:   p.Status == store.PayoutStatusPending && !f.Short(),
		})
	}
	return rows, next, total, nil
}

const payoutCursorPrefix = "p:"

func encodePayoutCursor(p store.PayoutRequest) string {
	return base64.RawURLEncoding.EncodeToString([]byte(payoutCursorPrefix + strconv.FormatInt(p.CreatedAt.UnixNano(), 10) + ":" + p.ID))
}

func decodePayoutCursor(cursor string) (store.PayoutCursor, error) {
	if cursor == "" {
		return store.PayoutCursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return store.PayoutCursor{}, ErrInvalidPageToken
	}
	rest, ok := strings.CutPrefix(string(raw), payoutCursorPrefix)
	stamp, id, found := strings.Cut(rest, ":")
	nanos, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || !found || id == "" || err != nil {
		return store.PayoutCursor{}, ErrInvalidPageToken
	}
	return store.PayoutCursor{CreatedAt: time.Unix(0, nanos), ID: id}, nil
}
