package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const (
	sellerMoneyAggregate    = "SellerMoney"
	unmatchedMoneyAggregate = "UnmatchedMoney"
)

// SellerMoneyRows builds the outbox rows of the seller's money and of money that fits no order.
func SellerMoneyRows() store.SellerMoneyRows {
	return store.SellerMoneyRows{Payout: payoutChangedRow, Balance: sellerBalanceRow, Unmatched: unmatchedMoneyRow}
}

func payoutChangedRow(p store.PayoutRequest) (outbox.Row, error) {
	at := timestamppb.New(p.UpdatedAt)
	return moneyRow(fmt.Sprintf("payout-changed:%s:%d", p.ID, p.Version), sellerMoneyAggregate, p.SellerID, at, &paymentv1.PayoutChanged{
		PayoutId: p.ID, SellerId: p.SellerID, Amount: p.Amount, Status: p.Status, Failure: p.Failure, RejectReason: p.RejectReason,
		Version: p.Version, ChangedAt: at,
	})
}

func sellerBalanceRow(c store.BalanceChange) (outbox.Row, error) {
	at := timestamppb.New(c.At)
	return moneyRow(fmt.Sprintf("seller-balance:%s:%s", enumtext.Of(c.Change), c.ID), sellerMoneyAggregate, c.SellerID, at,
		&paymentv1.SellerBalanceChanged{
			Id: c.ID, SellerId: c.SellerID, Change: c.Change, Amount: c.Amount, OrderId: c.OrderID, DebtCause: c.DebtCause,
			AdjustmentReason: c.Reason, ChangedAt: at,
		})
}

func unmatchedMoneyRow(c store.UnmatchedChange) (outbox.Row, error) {
	at := timestamppb.New(c.At)
	return moneyRow(fmt.Sprintf("unmatched-money:%s:%d", c.ID, c.Version), unmatchedMoneyAggregate, c.ID, at,
		&paymentv1.UnmatchedMoneyChanged{
			Id: c.ID, BuyerId: c.BuyerID, OrderId: c.OrderID, Amount: c.Amount, Reason: c.Reason, State: c.State,
			PaymentMethod: c.Method, Version: c.Version, ChangedAt: at,
		})
}

func moneyRow(eventID, aggregate, key string, at *timestamppb.Timestamp, m proto.Message) (outbox.Row, error) {
	eventType := string(m.ProtoReflect().Descriptor().FullName())
	payload, err := proto.Marshal(m)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal %s: %w", eventType, err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: eventType, OccurredAt: at, Payload: payload})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{EventID: eventID, AggregateType: aggregate, AggregateID: key, EventType: eventType, Payload: value}, nil
}
