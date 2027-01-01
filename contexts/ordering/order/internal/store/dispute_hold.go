package store

import (
	"context"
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

func (h Holds) Open() *DisputeHold { return nil }

func (h Holds) Shown() bool { return false }

func (h Holds) SettledSince(at time.Time) bool { return false }

func (h Holds) RejectedAt() *time.Time { return nil }

func (h Holds) Until() *time.Time { return nil }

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
