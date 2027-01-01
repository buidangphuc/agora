package events_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type codes = []notificationv1.NotificationCode

func rejectedClaim() proto.Message {
	e := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageRejected)
	e.PreviousStage, e.Actor, e.ActorIsSeller = orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER, actorSeller, true
	return e
}

func disputedClaim() proto.Message {
	e := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageInDispute)
	e.PreviousStage, e.Actor, e.ActorIsBuyer, e.OrderMoneyHeld = stageRejected, actorBuyer, true, true
	return e
}

func lostClaim() proto.Message {
	e := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageRejected)
	e.PreviousStage, e.Actor = stageInDispute, actorDispute
	return e
}

func ruledClaim(stage orderv1.UndoStage) []proto.Message {
	return []proto.Message{ruled(stage, 100000, 0), claim(orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED, 0)}
}

func reportedCash() proto.Message {
	e := progress(stageSaysPaid, channelCash, 70000)
	e.PreviousStage, e.Actor, e.ActorIsSeller, e.MoneyState = stageOwes, actorSeller, true, cashSaid
	return e
}

func owedCash() proto.Message {
	e := decidedFor(payments[1], kindReturn, 0, stageOwes)
	e.Actor, e.ActorIsSeller = actorSeller, true
	return e
}

func disputedCash(previous orderv1.UndoStage) proto.Message {
	e := progress(stageInDispute, channelCash, 70000)
	e.PreviousStage, e.Actor, e.ActorIsBuyer = previous, actorBuyer, true
	return e
}

func confirmedCash() proto.Message {
	e := progress(stageUndoDone, channelCash, 70000)
	e.PreviousStage, e.Actor, e.ActorIsBuyer = stageInDispute, actorBuyer, true
	return e
}

func TestADisputeIsToldOnceFromOpeningToEnd(t *testing.T) {
	for name, tc := range map[string]struct {
		events        []proto.Message
		buyer, seller codes
	}{
		"rejected, refund by ruling": {
			append([]proto.Message{rejectedClaim(), disputedClaim()}, ruledClaim(stageBooking)...),
			codes{codeRejected, codeRuledBuyer},
			codes{codeDisputeOpened, codeRuledSeller},
		},
		"rejected, cash by ruling": {
			append([]proto.Message{rejectedClaim(), disputedClaim()}, ruledClaim(stageOwesRuled)...),
			codes{codeRejected, codeOwesRuledBuyer},
			codes{codeDisputeOpened, codeOwesRuledSeller},
		},
		"rejected, lost": {
			[]proto.Message{rejectedClaim(), disputedClaim(), lostClaim()},
			codes{codeRejected, codeNotUpheldBuyer},
			codes{codeDisputeOpened, codeNotUpheldSeller},
		},
		"reported, paid by ruling": {
			[]proto.Message{reportedCash(), disputedCash(stageSaysPaid), endOfCash(stageOwesRuled, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, 70000)},
			codes{codeSaysPaid, codeOwesRuledBuyer},
			codes{codeDisputeOpened, codeOwesRuledSeller},
		},
		"reported, lost": {
			[]proto.Message{reportedCash(), disputedCash(stageSaysPaid), endOfCash(stageUndoDone, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, 70000)},
			codes{codeSaysPaid, codeNotUpheldBuyer},
			codes{codeDisputeOpened, codeNotUpheldSeller},
		},
		"owed, lost": {
			[]proto.Message{owedCash(), disputedCash(stageOwes), endOfCash(stageCashClosed, cashClosed, 70000)},
			codes{codeOwesBuyer, codeNotUpheldBuyer},
			codes{codeDisputeOpened, codeNotUpheldSeller},
		},
		"owed, rejected by staff": {
			[]proto.Message{owedCash(), disputedCash(stageOwes), endOfCash(stageOwes, cashOwed, 70000)},
			codes{codeOwesBuyer, codeNotUpheldBuyer},
			codes{codeDisputeOpened, codeNotUpheldSeller},
		},
		"owed, reported during the dispute": {
			[]proto.Message{owedCash(), disputedCash(stageOwes), endOfCash(stageSaysPaid, cashSaid, 70000)},
			codes{codeOwesBuyer, codeNotUpheldBuyer},
			codes{codeDisputeOpened, codeNotUpheldSeller},
		},
		"owed, buyer confirms": {
			[]proto.Message{owedCash(), disputedCash(stageOwes), confirmedCash()},
			codes{codeOwesBuyer},
			codes{codeDisputeOpened, codeEndedByBuyer},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pool := newDB(t)
			h := events.NewOrderHandler(pool, nil)
			for i, msg := range tc.events {
				typ := undoProgressType
				switch msg.(type) {
				case *orderv1.ReturnChanged:
					typ = returnChangedType
				case *orderv1.UndoDecided:
					typ = undoDecidedType
				}
				for range 2 {
					send(t, h, fmt.Sprintf("e%d", i), typ, msg)
				}
			}
			wantCodes(t, pool, "B1", tc.buyer...)
			wantCodes(t, pool, "S1", tc.seller...)
		})
	}
}

func TestBothReadersOfARulingOrNone(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewOrderHandler(pool, nil)
	raw := envelopeOf(t, "e-ruled", undoDecidedType, ruled(stageOwesRuled, 70000, 0))
	failInsertsFor(t, owner, "S1")

	requireTransient(t, deliver(h, raw))
	if got, ledger := totalNotifications(t, pool), ledgerRows(t, pool, "e-ruled"); got != 0 || ledger != 0 {
		t.Fatalf("notifications = %d, ledger rows = %d, want none", got, ledger)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)
	wantCodes(t, pool, "B1", codeOwesRuledBuyer)
	wantCodes(t, pool, "S1", codeOwesRuledSeller)
}

func TestARulingTellsNoErasedPerson(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	var logs bytes.Buffer
	h := events.NewOrderHandler(pool, slog.New(slog.NewTextHandler(&logs, nil)))
	eraser := store.NewEraser(pool)
	if _, err := eraser.Erase(context.Background(), "gone-marked"); err != nil {
		t.Fatal(err)
	}
	ageAndPurge(t, owner, pool)
	if _, err := eraser.Erase(context.Background(), "gone-fresh"); err != nil {
		t.Fatal(err)
	}

	fresh := ruled(stageOwesRuled, 70000, 0)
	fresh.BuyerId, fresh.SellerId = "reader-1", "gone-fresh"
	marked := ruled(stageOwesRuled, 70000, 0)
	marked.BuyerId, marked.SellerId, marked.SellerErased = "reader-2", "gone-marked", true
	send(t, h, "e-fresh", undoDecidedType, fresh)
	send(t, h, "e-marked", undoDecidedType, marked)

	wantCodes(t, pool, "gone-fresh")
	wantCodes(t, pool, "gone-marked")
	wantCodes(t, pool, "reader-1", codeOwesRuledBuyer)
	wantCodes(t, pool, "reader-2", codeOwesRuledBuyer)
	for _, id := range []string{"e-fresh", "e-marked"} {
		if ledgerRows(t, pool, id) != 1 {
			t.Errorf("%s is not acknowledged", id)
		}
	}
	if out := logs.String(); strings.Contains(out, "gone-") || strings.Contains(out, "reader-") {
		t.Errorf("logs name an id: %q", out)
	}
}
