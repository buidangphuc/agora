package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// Refund sources.
const (
	RefundSourceSellerOrAdmin = "SELLER_OR_ADMIN"
	RefundSourceReturn        = "RETURN"
	RefundSourceOrderCancel   = "ORDER_CANCEL"
	RefundSourceLegacy        = "LEGACY"
)

// Refund is what a buyer reads about one booked undo that sends money of a payment back.
type Refund struct {
	ID              string
	PaymentID       string
	Source          string
	SourceID        string
	RequestedAmount int64
	Amount          int64
	XuAmount        int64
	Reason          string
	CreatedAt       time.Time
	ProviderStatus  ProviderRefundStatus
}

// RefundOf reads one booked undo of a payment as its refund.
func RefundOf(r UndoRow, createdAt time.Time, status ProviderRefundStatus) Refund {
	u := r.Undo
	out := Refund{
		ID: u.ID, PaymentID: r.PaymentID, Source: RefundSourceOrderCancel, SourceID: u.OrderID, Reason: "order_cancelled",
		RequestedAmount: u.Money + u.Xu, Amount: u.Money, XuAmount: u.Xu, CreatedAt: createdAt, ProviderStatus: status,
	}
	switch u.Kind {
	case orderv1.UndoKind_UNDO_KIND_RETURN:
		out.Source, out.SourceID, out.Reason, out.RequestedAmount = RefundSourceReturn, u.ReturnID, "return_refunded", u.Asked
	case orderv1.UndoKind_UNDO_KIND_GOODWILL:
		out.Source, out.SourceID, out.Reason, out.RequestedAmount = RefundSourceSellerOrAdmin, strings.TrimPrefix(u.ID, "rpc:"), "goodwill", u.Asked
	}
	if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		out.Amount = r.LateMoney
	}
	return out
}

func (s *PostgresSettlementLedger) ListRefunds(ctx context.Context, paymentID string) ([]Refund, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.undo_id, u.order_id, u.payment_id, u.return_id, u.kind, u.channel, u.asked_value, u.money, u.xu,
			u.late_money, u.created_at, COALESCE(p.status, '')
		FROM payment_undos u LEFT JOIN provider_refunds p ON p.id = u.transfer_id
		WHERE u.payment_id = $1 AND u.state = $2 ORDER BY u.created_at, u.undo_id`, paymentID, enumtext.Of(undoBooked))
	if err != nil {
		return nil, fmt.Errorf("list refunds: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Refund, error) {
		var r UndoRow
		var kind, channel string
		var createdAt time.Time
		var status string
		u := &r.Undo
		if err := row.Scan(&u.ID, &u.OrderID, &r.PaymentID, &u.ReturnID, &kind, &channel, &u.Asked, &u.Money, &u.Xu, &r.LateMoney,
			&createdAt, &status); err != nil {
			return Refund{}, err
		}
		u.Kind, _ = enumtext.Parse[orderv1.UndoKind](kind)
		u.Channel, _ = enumtext.Parse[orderv1.UndoChannel](channel)
		return RefundOf(r, createdAt, parseWord[ProviderRefundStatus](status)), nil
	})
	if err != nil {
		return nil, fmt.Errorf("list refunds: %w", err)
	}
	return out, nil
}
