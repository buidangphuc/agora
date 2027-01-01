package store

import (
	"context"
	"errors"
	"slices"
	"time"
)

type HoldEnd string

const (
	HoldRuledForBuyer   HoldEnd = "ruled_for_buyer"
	HoldRuledForSeller  HoldEnd = "ruled_for_seller"
	HoldDisputeRejected HoldEnd = "dispute_rejected"
	HoldCashConfirmed   HoldEnd = "cash_confirmed"
	HoldClosedByStaff   HoldEnd = "closed_by_staff"
)

const (
	DisputeLate         = 5 * 24 * time.Hour
	HoldUnconfirmedLate = 24 * time.Hour
	DisputeAgainAfter   = time.Minute
)

var (
	ErrDisputeOpen       = errors.New("a dispute about this return is open already")
	ErrDisputeNotAllowed = errors.New("this return cannot be disputed")
)

func AwardLimit(UndoInput, OrderReturn) (Award, error) { return Award{}, nil }

func MayDispute(UndoInput, OrderReturn, time.Time) error { return nil }

func HoldClosable(DisputeHold, time.Time) bool { return false }

type DisputeHold struct {
	DisputeID, ReturnID, OrderID string
	OpenedAt, AskedAt            time.Time
	AwardGoods, AwardShipping    int64
	ConfirmedAt, ClosedAt        *time.Time
	End                          HoldEnd
	Until                        *time.Time
	Version                      int32
}

type Holds []DisputeHold

func (h Holds) Open() *DisputeHold {
	for i := range h {
		if h[i].ClosedAt == nil {
			return &h[i]
		}
	}
	return nil
}

func (h Holds) Shown() bool {
	open := h.Open()
	return open != nil && open.ConfirmedAt != nil
}

func (h Holds) SettledSince(at time.Time) bool {
	return slices.ContainsFunc(h, func(d DisputeHold) bool {
		settled := d.End == HoldRuledForBuyer || d.End == HoldRuledForSeller || d.End == HoldDisputeRejected
		return settled && d.ClosedAt != nil && !d.ClosedAt.Before(at)
	})
}

func (h Holds) RejectedAt() *time.Time {
	return latest(h, func(d DisputeHold) *time.Time {
		if d.End != HoldDisputeRejected {
			return nil
		}
		return d.ClosedAt
	})
}

func (h Holds) Until() *time.Time {
	return latest(h, func(d DisputeHold) *time.Time { return d.Until })
}

func latest(h Holds, of func(DisputeHold) *time.Time) *time.Time {
	var out *time.Time
	for _, d := range h {
		if at := of(d); at != nil && (out == nil || at.After(*out)) {
			out = at
		}
	}
	return out
}

type HoldAsk struct{ ReturnID, OrderID, DisputeID, BuyerID string }

type Award struct {
	Goods, Shipping int64
	Limit           int64
	Fixed           bool
}

type HoldAnswer struct {
	SellerID string
	Award    Award
}

type DisputeNews struct {
	DisputeID, OrderID, ReturnID string
	Version                      int32
	At                           time.Time
}

type Ruling struct {
	DisputeNews
	End   HoldEnd
	Award int64
	Whole bool
}

type DisputeHoldRepository interface {
	OpenDisputeHold(ctx context.Context, ask HoldAsk, now time.Time) (HoldAnswer, error)
	ConfirmDispute(ctx context.Context, n DisputeNews, now time.Time) error
	RuleReturn(ctx context.Context, r Ruling, now time.Time) (OrderReturn, bool, error)
	CloseDisputeHold(ctx context.Context, returnID, note string, now time.Time) error
}

func (r *PostgresReturnRepository) OpenDisputeHold(context.Context, HoldAsk, time.Time) (HoldAnswer, error) {
	return HoldAnswer{}, nil
}

func (r *PostgresReturnRepository) ConfirmDispute(context.Context, DisputeNews, time.Time) error {
	return nil
}

func (r *PostgresReturnRepository) CloseDisputeHold(context.Context, string, string, time.Time) error {
	return nil
}
