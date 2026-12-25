package events_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type notifyingCase struct {
	name    string
	handler func(events.TxBeginner, events.SenderNames) consume.Handler
	raw     []byte
}

func notifyingCases(t *testing.T) []notifyingCase {
	t.Helper()
	return []notifyingCase{
		{"chat", func(p events.TxBeginner, n events.SenderNames) consume.Handler {
			return events.NewChatHandler(p, n, nil)
		}, chatEnvelope(t, "evt-1", sellerReply())},
		{"order", func(p events.TxBeginner, _ events.SenderNames) consume.Handler {
			return events.NewOrderHandler(p, nil)
		}, envelopeOf(t, "evt-1", orderShippedType, shipped())},
		{"listing", func(p events.TxBeginner, _ events.SenderNames) consume.Handler {
			return events.NewListingHandler(p, defaultThreshold, nil)
		}, priceEvent(t, "evt-1", "listing_1", 80)},
	}
}

func readyTx() *scriptedTx {
	price := int64(100)
	return &scriptedTx{
		price:       &price,
		subscribers: map[notificationv1.AlertType][]string{priceDrop: {"user_a"}},
	}
}

func TestABeginFailureIsTransientAndTouchesNothing(t *testing.T) {
	down := errors.New("db down")
	for _, tc := range notifyingCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			pool := &scriptedPool{tx: readyTx(), beginErr: down}
			resolver := &fakeNames{name: "Shop"}
			err := deliver(tc.handler(pool, resolver), tc.raw)
			requireTransient(t, err)
			if !errors.Is(err, down) {
				t.Fatalf("error %v does not carry the cause", err)
			}
			if pool.begins != 1 || len(resolver.calls) != 0 || len(pool.tx.statements) != 0 {
				t.Fatalf("begins=%d name lookups=%d statements=%q, want 1, 0 and none", pool.begins, len(resolver.calls), pool.tx.statements)
			}
		})
	}
}

func TestACommitFailureIsTransientSoTheRecordIsRetried(t *testing.T) {
	lost := errors.New("connection lost")
	for _, tc := range notifyingCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			tx := readyTx()
			tx.commitErr = lost
			err := deliver(tc.handler(&scriptedPool{tx: tx}, nil), tc.raw)
			requireTransient(t, err)
			if !errors.Is(err, lost) {
				t.Fatalf("error %v does not carry the cause", err)
			}
			if len(tx.created) != 1 || tx.commits != 1 {
				t.Fatalf("notifications=%d commits=%d, want 1 and 1", len(tx.created), tx.commits)
			}
		})
	}
}

func TestADuplicateEventHasNoEffectAndNoCommit(t *testing.T) {
	for _, tc := range notifyingCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			tx := readyTx()
			tx.duplicate = true
			mustDeliver(t, tc.handler(&scriptedPool{tx: tx}, nil), tc.raw)
			if len(tx.statements) != 1 || tx.commits != 0 || tx.rollbacks != 1 {
				t.Fatalf("statements=%q commits=%d rollbacks=%d, want only the ledger insert, 0 and 1", tx.statements, tx.commits, tx.rollbacks)
			}
		})
	}
}

func TestALedgerFailureIsTransientWithoutCommit(t *testing.T) {
	down := errors.New("db down")
	for _, tc := range notifyingCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			tx := readyTx()
			tx.dedupeErr = down
			err := deliver(tc.handler(&scriptedPool{tx: tx}, nil), tc.raw)
			requireTransient(t, err)
			if !errors.Is(err, down) {
				t.Fatalf("error %v does not carry the cause", err)
			}
			if len(tx.created) != 0 || tx.commits != 0 {
				t.Fatalf("notifications=%d commits=%d, want none", len(tx.created), tx.commits)
			}
		})
	}
}

func TestRollbackSurvivesACancelledCaller(t *testing.T) {
	for _, tc := range notifyingCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			tx := readyTx()
			tx.onInsert = cancel
			tx.commitErr = context.Canceled
			err := tc.handler(&scriptedPool{tx: tx}, nil)(ctx, record(tc.raw))
			requireTransient(t, err)
			if ctx.Err() == nil {
				t.Fatal("the caller context was not cancelled during the effect")
			}
			if tx.rollbacks != 1 || len(tx.rollbackErrs) != 0 {
				t.Fatalf("rollbacks=%d on cancelled contexts %v, want 1 on a live context", tx.rollbacks, tx.rollbackErrs)
			}
		})
	}
}
