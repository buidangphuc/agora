package payment

import (
	"context"
	"encoding/base64"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type QueuedPayout struct {
	Payout        store.PayoutRequest
	SellerBalance int64
	CanApprove    bool
	MoneyShort    bool
	XuIncome      int64
	XuShareBps    int32
	NeedsReview   bool
	SellerBanned  bool
}

const (
	xuIncomeWindow = 30 * 24 * time.Hour
	fullShareBps   = 10000
)

type xuReview struct {
	percent int
	min     int64
}

func WithXuReview(percent int, minimum int64) Option {
	return func(s *Service) { s.xuReview = xuReview{percent: percent, min: minimum} }
}

func (x xuReview) judge(income store.XuIncome) (shareBps int32, review bool) {
	if income.Xu <= 0 || income.Sales <= 0 {
		return 0, false
	}
	share := new(big.Int).Mul(big.NewInt(income.Xu), big.NewInt(fullShareBps))
	bps := min(share.Div(share, big.NewInt(income.Sales)).Int64(), fullShareBps)
	return int32(bps), x.percent > 0 && bps >= int64(x.percent)*100 && income.Xu >= x.min
}

func (s *Service) ListPayouts(ctx context.Context, f store.PayoutFilter, cursor string, pageSize int) ([]QueuedPayout, string, int64, error) {
	after, err := decodePayoutCursor(cursor)
	if err != nil {
		return nil, "", 0, err
	}
	if f.TransferCode != "" {
		if f.TransferCode, err = checkTransferCode(f.TransferCode); err != nil {
			return nil, "", 0, err
		}
	}
	payouts, total, err := s.walletRepo.ListPayouts(ctx, f, after, pageSize+1)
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
	refs := make([]store.PayoutRef, 0, len(payouts))
	for _, p := range payouts {
		sellers = append(sellers, p.SellerID)
		refs = append(refs, store.PayoutRef{SellerID: p.SellerID, RequestedAt: p.CreatedAt})
	}
	slices.Sort(sellers)
	sellers = slices.Compact(sellers)
	funds, err := s.ledgerRepo.PayoutFunds(ctx, refs)
	if err != nil {
		return nil, "", 0, err
	}
	incomes, err := s.ledgerRepo.XuIncome(ctx, sellers, s.now().Add(-xuIncomeWindow))
	if err != nil {
		return nil, "", 0, err
	}
	banned, err := s.walletRepo.BannedSellers(ctx, sellers)
	if err != nil {
		return nil, "", 0, err
	}
	rows := make([]QueuedPayout, 0, len(payouts))
	for i, p := range payouts {
		money, income := funds[i], incomes[p.SellerID]
		share, review := s.xuReview.judge(income)
		rows = append(rows, QueuedPayout{
			Payout:        p,
			SellerBalance: money.Balance,
			CanApprove:    p.Status == store.PayoutStatusPending && !p.AccountErased && p.AccountNumber != "" && !money.Short(),
			MoneyShort:    p.Status == store.PayoutStatusProcessing && money.Short(),
			XuIncome:      income.Xu,
			XuShareBps:    share,
			NeedsReview:   review,
			SellerBanned:  banned[p.SellerID],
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
