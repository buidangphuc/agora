package events_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	payoutChangedType  = "platform.payment.v1.PayoutChanged"
	balanceChangedType = "platform.payment.v1.SellerBalanceChanged"
	unmatchedType      = "platform.payment.v1.UnmatchedMoneyChanged"

	walletPage = "/seller/wallet"
)

const (
	codePayoutApproved   = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_APPROVED_SELLER
	codePayoutPaid       = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_PAID_SELLER
	codePayoutFailed     = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_FAILED_SELLER
	codePayoutRejected   = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_REJECTED_SELLER
	codeReleased         = notificationv1.NotificationCode_NOTIFICATION_CODE_MONEY_RELEASED_SELLER
	codeDebtOpened       = notificationv1.NotificationCode_NOTIFICATION_CODE_DEBT_OPENED_SELLER
	codeDebtClosed       = notificationv1.NotificationCode_NOTIFICATION_CODE_DEBT_CLOSED_SELLER
	codeCredited         = notificationv1.NotificationCode_NOTIFICATION_CODE_WALLET_CREDITED_SELLER
	codeDebited          = notificationv1.NotificationCode_NOTIFICATION_CODE_WALLET_DEBITED_SELLER
	codeUnmatched        = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_BUYER
	codeUnmatchedArrived = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_ARRIVED_BUYER
	codeUnmatchedByHand  = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_BY_HAND_BUYER
	codeUnmatchedDelayed = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_DELAYED_BUYER
)

func numbersOf(e protoreflect.Enum) []int32 {
	values := e.Descriptor().Values()
	var out []int32
	for i := range values.Len() {
		out = append(out, int32(values.Get(i).Number()))
	}
	return append(out, 99)
}

func requireLetter(t *testing.T, typ string, msg proto.Message, want *told) {
	t.Helper()
	tx := &scriptedTx{}
	mustDeliver(t, events.NewPaymentHandler(&scriptedPool{tx: tx}, nil), envelopeOf(t, "e1", typ, msg))
	if want == nil {
		if len(tx.created) != 0 {
			t.Errorf("%T %v: told %v, want nobody", msg, msg, tx.created)
		}
		return
	}
	if len(tx.created) != 1 {
		t.Errorf("%T %v: notices = %v, want %v", msg, msg, tx.created, *want)
		return
	}
	n := tx.created[0]
	audience := toSeller
	if strings.HasSuffix(want.code.String(), "_BUYER") {
		audience = toBuyer
	}
	if n.GetUserId() != want.user || n.GetCode() != want.code || n.GetLinkUrl() != want.link || !proto.Equal(n.GetParams(), want.params) ||
		n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY || n.GetAudience() != audience {
		t.Errorf("%T %v: notice = %v, want %s %v %v %s", msg, msg, n, want.user, want.code, want.params, want.link)
	}
}

func text(s string) *string {
	if s == "" {
		return nil
	}
	return proto.String(s)
}

func everyPayout(t *testing.T) {
	codes := map[paymentv1.PayoutStatus]notificationv1.NotificationCode{
		paymentv1.PayoutStatus_PAYOUT_STATUS_UNSPECIFIED: 0,
		paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING:     0,
		paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING:  codePayoutApproved,
		paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED:   codePayoutPaid,
		paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED:    codePayoutRejected,
		paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED:      codePayoutFailed,
		99: 0,
	}
	for _, number := range numbersOf(paymentv1.PayoutStatus(0)) {
		status := paymentv1.PayoutStatus(number)
		code, known := codes[status]
		if !known {
			t.Fatalf("the table does not name %v", status)
		}
		for _, failure := range numbersOf(paymentv1.PayoutFailure(0)) {
			for _, reason := range numbersOf(paymentv1.PayoutRejectReason(0)) {
				e := &paymentv1.PayoutChanged{
					PayoutId: "P1", SellerId: "S1", Amount: 70000, Status: status,
					Failure: paymentv1.PayoutFailure(failure), RejectReason: paymentv1.PayoutRejectReason(reason), Version: 2,
				}
				var want *told
				if code != 0 {
					p := &set{Amount: money(70000)}
					if code == codePayoutFailed {
						p.PayoutFailure = e.Failure.Enum()
					}
					if code == codePayoutRejected {
						p.PayoutRejectReason = e.RejectReason.Enum()
					}
					want = &told{"S1", code, p, walletPage}
				}
				requireLetter(t, payoutChangedType, e, want)
			}
		}
	}
}

func balanceRow(e *paymentv1.SellerBalanceChanged) *told {
	p := &set{Amount: money(e.Amount)}
	adjusted := func() { p.AdjustmentReason = e.AdjustmentReason.Enum() }
	switch e.Change {
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED:
		p.OrderId = text(e.OrderId)
		return &told{"S1", codeReleased, p, "/seller/orders/" + e.OrderId}
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED:
		p.OrderId, p.DebtCause = text(e.OrderId), e.DebtCause.Enum()
		return &told{"S1", codeDebtOpened, p, walletPage}
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED:
		if e.AdjustmentReason != 0 {
			adjusted()
		}
		return &told{"S1", codeDebtClosed, p, walletPage}
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED:
		p.OrderId = text(e.OrderId)
		adjusted()
		switch {
		case e.Amount > 0:
			return &told{"S1", codeCredited, p, walletPage}
		case e.Amount < 0:
			p.Amount = money(-e.Amount)
			return &told{"S1", codeDebited, p, walletPage}
		}
	}
	return nil
}

func everyBalance(t *testing.T) {
	named := []paymentv1.SellerBalanceChange{
		paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_UNSPECIFIED,
		paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED,
		paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED,
		paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED,
		paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED,
		99,
	}
	for _, number := range numbersOf(paymentv1.SellerBalanceChange(0)) {
		change := paymentv1.SellerBalanceChange(number)
		if !slices.Contains(named, change) {
			t.Fatalf("the table does not name %v", change)
		}
		for _, amount := range []int64{70000, 0, -70000} {
			for _, order := range []string{"O1", ""} {
				for _, cause := range numbersOf(paymentv1.SellerDebtCause(0)) {
					for _, reason := range numbersOf(paymentv1.AdjustmentReason(0)) {
						e := &paymentv1.SellerBalanceChanged{
							Id: "B1", SellerId: "S1", Change: change, Amount: amount, OrderId: order,
							DebtCause: paymentv1.SellerDebtCause(cause), AdjustmentReason: paymentv1.AdjustmentReason(reason),
						}
						if change == paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED && order == "" {
							h := events.NewPaymentHandler(&scriptedPool{tx: &scriptedTx{}}, nil)
							requirePermanent(t, deliver(h, envelopeOf(t, "e1", balanceChangedType, e)))
							continue
						}
						requireLetter(t, balanceChangedType, e, balanceRow(e))
					}
				}
			}
		}
	}
}

func unmatchedRow(e *paymentv1.UnmatchedMoneyChanged) *told {
	p := &set{Amount: money(e.Amount), OrderId: text(e.OrderId)}
	link := "/account/orders"
	if e.OrderId != "" {
		link += "/" + e.OrderId
	}
	switch {
	case e.State == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY && e.Version == 1:
		p.UnmatchedReason = e.Reason.Enum()
		return &told{"B1", codeUnmatched, p, link}
	case e.State == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID:
		p.PaymentMethod = e.PaymentMethod.Enum()
		return &told{"B1", codeUnmatchedArrived, p, link}
	case e.State == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND:
		return &told{"B1", codeUnmatchedByHand, p, link}
	case e.State == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK && e.Version == 2:
		return &told{"B1", codeUnmatchedDelayed, p, link}
	}
	return nil
}

func everyUnmatched(t *testing.T) {
	named := []paymentv1.UndoTransferState{
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_UNSPECIFIED,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND,
		99,
	}
	for _, number := range numbersOf(paymentv1.UndoTransferState(0)) {
		state := paymentv1.UndoTransferState(number)
		if !slices.Contains(named, state) {
			t.Fatalf("the table does not name %v", state)
		}
		for version := int32(1); version <= 5; version++ {
			for _, order := range []string{"O1", ""} {
				for _, reason := range numbersOf(paymentv1.UnmatchedMoneyReason(0)) {
					e := &paymentv1.UnmatchedMoneyChanged{
						Id: "U1", BuyerId: "B1", OrderId: order, Amount: 70000, Reason: paymentv1.UnmatchedMoneyReason(reason),
						State: state, PaymentMethod: methodMomo, Version: version,
					}
					requireLetter(t, unmatchedType, e, unmatchedRow(e))
				}
			}
		}
	}
}

func TestEveryPaymentEventGivesTheNoticeOfTheTable(t *testing.T) {
	t.Run("payout", everyPayout)
	t.Run("balance", everyBalance)
	t.Run("unmatched money", everyUnmatched)
}

func unmatched(id string, state paymentv1.UndoTransferState, version int32) *paymentv1.UnmatchedMoneyChanged {
	return &paymentv1.UnmatchedMoneyChanged{
		Id: id, BuyerId: "B1", OrderId: "O1", Amount: 70000, State: state, Version: version, PaymentMethod: methodMomo,
		Reason: paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_DUPLICATE_PAYMENT,
	}
}

func TestARetryOfATransferIsToldOnce(t *testing.T) {
	onTheWay := paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	stuck := paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK
	paid := paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
	tx := &scriptedTx{}
	h := events.NewPaymentHandler(&scriptedPool{tx: tx}, nil)
	for i, e := range []*paymentv1.UnmatchedMoneyChanged{
		unmatched("U1", onTheWay, 1), unmatched("U1", stuck, 2), unmatched("U1", onTheWay, 3), unmatched("U1", stuck, 4), unmatched("U1", paid, 5),
		unmatched("U2", onTheWay, 1), unmatched("U2", paid, 2),
	} {
		send(t, h, fmt.Sprintf("e%d", i), unmatchedType, e)
	}
	var got []notificationv1.NotificationCode
	for _, n := range tx.created {
		got = append(got, n.GetCode())
	}
	want := []notificationv1.NotificationCode{codeUnmatched, codeUnmatchedDelayed, codeUnmatchedArrived, codeUnmatched, codeUnmatchedArrived}
	if !slices.Equal(got, want) {
		t.Errorf("codes = %v, want %v", got, want)
	}
}

func TestAPaymentEventWithoutAReaderIsAcknowledged(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	nobody := unmatched("U-secret", paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID, 2)
	nobody.BuyerId = ""
	for typ, msg := range map[string]proto.Message{
		unmatchedType:     nobody,
		payoutChangedType: &paymentv1.PayoutChanged{PayoutId: "P-secret", Status: paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED},
	} {
		logs.Reset()
		tx := &scriptedTx{}
		send(t, events.NewPaymentHandler(&scriptedPool{tx: tx}, logger), "e1", typ, msg)
		if len(tx.created) != 0 || tx.commits != 1 || !tx.ran("INSERT INTO processed_events ") {
			t.Errorf("%s: notices=%d commits=%d, want only the mark", typ, len(tx.created), tx.commits)
		}
		out := logs.String()
		if strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, typ) || strings.Contains(out, "secret") || strings.Contains(out, "O1") {
			t.Errorf("%s: log = %q", typ, out)
		}
	}

	for _, typ := range []string{"platform.payment.v1.PaymentSettled", "platform.payment.v1.UndoMoneyChanged"} {
		pool := &scriptedPool{tx: &scriptedTx{}}
		mustDeliver(t, events.NewPaymentHandler(pool, logger), envelope(t, "e1", typ, []byte("x")))
		if pool.begins != 0 {
			t.Errorf("%s asked the database", typ)
		}
	}
}

func TestABrokenPaymentEventIsPermanent(t *testing.T) {
	released := &paymentv1.SellerBalanceChanged{
		Id: "O1", SellerId: "S1", Amount: 70000,
		Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED,
	}
	for name, raw := range map[string][]byte{
		"no envelope":            []byte("\xff\xff"),
		"no payout":              envelope(t, "e1", payoutChangedType, []byte("\xff\xff")),
		"no event id":            envelopeOf(t, "", payoutChangedType, &paymentv1.PayoutChanged{SellerId: "S1"}),
		"released without order": envelopeOf(t, "e2", balanceChangedType, released),
	} {
		t.Run(name, func(t *testing.T) {
			tx := &scriptedTx{}
			requirePermanent(t, deliver(events.NewPaymentHandler(&scriptedPool{tx: tx}, nil), raw))
			if len(tx.created) != 0 || tx.commits != 0 {
				t.Errorf("notices=%d commits=%d, want nothing stored", len(tx.created), tx.commits)
			}
		})
	}
}
