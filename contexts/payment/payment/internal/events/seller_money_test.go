package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheEventsOfTheSellersMoneyMatchTheGoldenFiles(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	rows := events.SellerMoneyRows()

	check := func(name, eventID, aggregate, key, eventType string, row outbox.Row, err error, payload proto.Message) {
		t.Run(name, func(t *testing.T) {
			if err != nil {
				t.Fatal(err)
			}
			if row.EventID != eventID || row.AggregateType != aggregate || row.AggregateID != key || row.EventType != "platform.payment.v1."+eventType {
				t.Errorf("row = %s %s %s %s", row.EventID, row.AggregateType, row.AggregateID, row.EventType)
			}
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, payload)
		})
	}

	payout := func(name, eventID, id string, version int32, status store.PayoutStatus, failure paymentv1.PayoutFailure, reason paymentv1.PayoutRejectReason) {
		row, err := rows.Payout(store.PayoutRequest{
			ID: id, SellerID: "seller-1", Amount: 250000, Status: status, Failure: failure, RejectReason: reason, Version: version, UpdatedAt: at,
			BankCode: "VCB", AccountNumber: "0123456789", AccountName: "NGUYEN VAN A", TransferCode: "AGR0123456789AB", ResolvedBy: "staff",
		})
		check(name, eventID, "SellerMoney", "seller-1", "PayoutChanged", row, err, &paymentv1.PayoutChanged{})
	}
	payout("payout_approved", "payout-changed:payout-1:2", "payout-1", 2, store.PayoutStatusProcessing, 0, 0)
	payout("payout_paid", "payout-changed:payout-1:3", "payout-1", 3, store.PayoutStatusCompleted, 0, 0)
	payout("payout_failed", "payout-changed:payout-2:3", "payout-2", 3, paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED,
		paymentv1.PayoutFailure_PAYOUT_FAILURE_ACCOUNT_CLOSED, 0)
	payout("payout_rejected", "payout-changed:payout-3:2", "payout-3", 2, store.PayoutStatusRejected, 0,
		paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_NOT_COVERED)

	balance := func(name, eventID string, c store.BalanceChange) {
		c.SellerID, c.At = "seller-1", at
		row, err := rows.Balance(c)
		check(name, eventID, "SellerMoney", "seller-1", "SellerBalanceChanged", row, err, &paymentv1.SellerBalanceChanged{})
	}
	balance("order_released", "seller-balance:order_released:order-1", store.BalanceChange{
		ID: "order-1", Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED, Amount: 392000, OrderID: "order-1",
	})
	balance("debt_opened", "seller-balance:debt_opened:debt-1", store.BalanceChange{
		ID: "debt-1", Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED, Amount: 88135, OrderID: "order-2",
		DebtCause: paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND,
	})
	balance("debt_closed", "seller-balance:debt_closed:debt-1", store.BalanceChange{
		ID: "debt-1", Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED, Amount: 88135, OrderID: "order-2",
		DebtCause: paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND,
	})
	balance("balance_corrected", "seller-balance:corrected:adjustment-1", store.BalanceChange{
		ID: "adjustment-1", Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED, Amount: -4638, OrderID: "order-3",
		Reason: paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING,
	})

	loose := func(name, eventID string, version int32, state paymentv1.UndoTransferState) {
		row, err := rows.Unmatched(store.UnmatchedChange{
			ID: "receipt-1", BuyerID: "buyer-1", OrderID: "order-4", Amount: 392000,
			Reason: paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_ORDER_CANCELLED, State: state,
			Method: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_BANK, Version: version, At: at,
		})
		check(name, eventID, "UnmatchedMoney", "receipt-1", "UnmatchedMoneyChanged", row, err, &paymentv1.UnmatchedMoneyChanged{})
	}
	loose("unmatched_on_the_way", "unmatched-money:receipt-1:1", 1, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY)
	loose("unmatched_arrived", "unmatched-money:receipt-1:2", 2, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID)
}
