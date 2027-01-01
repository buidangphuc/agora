package events_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func payout(seller string, status paymentv1.PayoutStatus) *paymentv1.PayoutChanged {
	return &paymentv1.PayoutChanged{PayoutId: "P1", SellerId: seller, Amount: 70000, Status: status, Version: 2}
}

func TestAPaymentEventIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewPaymentHandler(pool, nil)
	returned := payout("S1", paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED)
	returned.Failure = paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK
	for i, e := range []*paymentv1.PayoutChanged{
		payout("S1", paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING),
		payout("S1", paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED),
		returned,
	} {
		id := fmt.Sprintf("payout-changed:P1:%d", i)
		send(t, h, id, payoutChangedType, e)
		send(t, h, id, payoutChangedType, e)
	}

	wantCodes(t, pool, "S1", codePayoutApproved, codePayoutPaid, codePayoutFailed)
	for _, n := range notificationsOf(t, pool, "S1") {
		if n.GetCode() == codePayoutFailed && n.GetParams().GetPayoutFailure() != returned.Failure {
			t.Errorf("failure = %v", n.GetParams().GetPayoutFailure())
		}
	}
}

func TestAFailedNoticeOfAPayoutIsRetried(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewPaymentHandler(pool, nil)
	raw := envelopeOf(t, "failed-1", payoutChangedType, payout("S1", paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED))
	failInserts(t, owner)

	requireTransient(t, deliver(h, raw))
	wantCodes(t, pool, "S1")
	if n := ledgerRows(t, pool, "failed-1"); n != 0 {
		t.Fatalf("marks = %d, want none", n)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)
	wantCodes(t, pool, "S1", codePayoutFailed)
}

func TestAnErasedReaderOfPaymentGetsNoNotice(t *testing.T) {
	pool := newDB(t)
	var logs bytes.Buffer
	var mu sync.Mutex
	h := events.NewPaymentHandler(pool, slog.New(slog.NewTextHandler(&lockedWriter{w: &logs, mu: &mu}, nil)))
	eraser := store.NewEraser(pool)
	ctx := context.Background()
	toldTo := func(reader string) (string, proto.Message) {
		if strings.Contains(reader, "buyer") {
			e := unmatched("U1", paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID, 2)
			e.BuyerId = reader
			return unmatchedType, e
		}
		return payoutChangedType, payout(reader, paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED)
	}

	for _, reader := range []string{"gone-buyer", "gone-seller"} {
		if _, err := eraser.Erase(ctx, reader); err != nil {
			t.Fatal(err)
		}
		typ, msg := toldTo(reader)
		send(t, h, "after-"+reader, typ, msg)
		wantCodes(t, pool, reader)
	}

	for i := range 20 {
		for _, kind := range []string{"buyer", "seller"} {
			reader := fmt.Sprintf("racer-%s-%d", kind, i)
			typ, msg := toldTo(reader)
			raw := envelopeOf(t, "race-"+reader, typ, msg)
			var wg sync.WaitGroup
			var erased, delivered error
			wg.Add(2)
			go func() { defer wg.Done(); _, erased = eraser.Erase(ctx, reader) }()
			go func() { defer wg.Done(); delivered = deliver(h, raw) }()
			wg.Wait()
			if erased != nil || delivered != nil {
				t.Fatalf("erase %v, deliver %v", erased, delivered)
			}
			wantCodes(t, pool, reader)
		}
	}

	send(t, h, "kept", payoutChangedType, payout("kept-seller", paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED))
	wantCodes(t, pool, "kept-seller", codePayoutPaid)

	mu.Lock()
	defer mu.Unlock()
	if out := logs.String(); strings.Contains(out, "gone-") || strings.Contains(out, "racer-") {
		t.Errorf("logs name an id: %q", out)
	}
}
