package events_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func goldenRow(t *testing.T, msg proto.Message) (row, reader string, code notificationv1.NotificationCode) {
	t.Helper()
	switch e := msg.(type) {
	case *paymentv1.PayoutChanged:
		rows := map[paymentv1.PayoutStatus]struct {
			row  string
			code notificationv1.NotificationCode
		}{
			paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING: {"payout approved", codePayoutApproved},
			paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED:  {"payout paid", codePayoutPaid},
			paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED:     {"payout failed", codePayoutFailed},
			paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED:   {"payout rejected", codePayoutRejected},
		}
		r := rows[e.GetStatus()]
		return r.row, e.GetSellerId(), r.code
	case *paymentv1.SellerBalanceChanged:
		switch e.GetChange() {
		case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED:
			return "order released", e.GetSellerId(), codeReleased
		case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED:
			return "debt opened", e.GetSellerId(), codeDebtOpened
		case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED:
			return "debt closed", e.GetSellerId(), codeDebtClosed
		case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED:
			if e.GetAmount() < 0 {
				return "correction", e.GetSellerId(), codeDebited
			}
			return "correction", e.GetSellerId(), codeCredited
		}
	case *paymentv1.UnmatchedMoneyChanged:
		switch e.GetState() {
		case paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY:
			return "loose money on its way", e.GetBuyerId(), codeUnmatched
		case paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID:
			return "loose money arrived", e.GetBuyerId(), codeUnmatchedArrived
		}
	}
	return "", "", 0
}

func TestTheGoldenEventsOfPaymentReachTheirReaders(t *testing.T) {
	files, err := filepath.Glob("../../../../payment/payment/internal/events/testdata/*.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var golden struct{ Envelope json.RawMessage }
			if err := json.Unmarshal(raw, &golden); err != nil {
				t.Fatal(err)
			}
			envelope := &eventsv1.EventEnvelope{}
			if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
				t.Fatal(err)
			}
			kind, err := protoregistry.GlobalTypes.FindMessageByURL(envelope.GetType())
			if err != nil {
				t.Fatalf("%s: %v", envelope.GetType(), err)
			}
			msg := kind.New().Interface()
			value := testkit.GoldenEvent(t, file, &eventsv1.EventEnvelope{}, msg)

			tx := &scriptedTx{}
			mustDeliver(t, events.NewPaymentHandler(&scriptedPool{tx: tx}, nil), value)

			if _, answer := msg.(*paymentv1.UndoMoneyChanged); answer {
				if len(tx.created) != 0 {
					t.Errorf("told %v, want nobody", tx.created)
				}
				return
			}
			row, reader, code := goldenRow(t, msg)
			if row == "" || reader == "" {
				t.Fatalf("the table does not know %v", msg)
			}
			seen[row] = true
			if len(tx.created) != 1 || tx.created[0].GetUserId() != reader || tx.created[0].GetCode() != code {
				t.Errorf("told = %v, want %s %v", tx.created, reader, code)
			}
		})
	}
	for _, row := range []string{
		"payout approved", "payout paid", "payout failed", "payout rejected", "order released",
		"debt opened", "debt closed", "correction", "loose money on its way", "loose money arrived",
	} {
		if !seen[row] {
			t.Errorf("no golden file of %s", row)
		}
	}
}
