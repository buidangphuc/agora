package events_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var errStoreDown = errors.New("connection reset by peer")

type memoryLedger struct {
	reads    int
	readErr  error
	writeErr error
	marked   []string
}

type ledgerRow struct {
	exists bool
	err    error
}

func (r ledgerRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*bool) = r.exists
	return nil
}

func (l *memoryLedger) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	l.reads++
	return ledgerRow{exists: slices.Contains(l.marked, args[0].(string)+"/"+args[1].(string)), err: l.readErr}
}

func (l *memoryLedger) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	if l.writeErr != nil {
		return pgconn.CommandTag{}, l.writeErr
	}
	l.marked = append(l.marked, args[0].(string)+"/"+args[1].(string))
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

type scriptedOrders struct {
	order    store.Order
	getErrs  []error
	writeErr error
	clearErr error

	gets, writes, clears int
}

func (s *scriptedOrders) GetOrder(context.Context, string) (store.Order, error) {
	s.gets++
	if s.gets <= len(s.getErrs) && s.getErrs[s.gets-1] != nil {
		return store.Order{}, s.getErrs[s.gets-1]
	}
	return s.order, nil
}

func (s *scriptedOrders) UpdateOrderStatusFrom(_ context.Context, _ string, to store.OrderStatus, _ []store.OrderStatus, _ string, _ ...store.StatusOption) (store.Order, error) {
	s.writes++
	if s.writeErr != nil {
		return store.Order{}, s.writeErr
	}
	paidAt := time.Now()
	s.order.Status, s.order.PaidAt = to, &paidAt
	if s.order.VoucherCode != "" {
		s.order.VoucherSettleState = store.VoucherSettleCommit
	}
	return s.order, nil
}

func (s *scriptedOrders) ClearVoucherSettleState(context.Context, string, int32) (bool, error) {
	s.clears++
	return s.clearErr == nil, s.clearErr
}

func (s *scriptedOrders) RecordDirectRefund(context.Context, store.DirectRefund) (bool, error) {
	s.writes++
	return s.writeErr == nil, s.writeErr
}

type ackKind string

const (
	acknowledged ackKind = "acknowledged"
	parked       ackKind = "parked"
	retried      ackKind = "retried"
)

func ackOf(err error) ackKind {
	switch {
	case err == nil:
		return acknowledged
	case errors.Is(err, events.ErrPermanent):
		return parked
	default:
		return retried
	}
}

func rawEnvelope(t *testing.T, eventID, eventType string, payload []byte) consume.Record {
	t.Helper()
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: eventType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Value: value}
}

func TestPaymentRecordIsAcknowledgedParkedOrRetried(t *testing.T) {
	failed := &paymentv1.PaymentSettled{OrderId: "o-1", Status: paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED}
	for _, tc := range []struct {
		name   string
		rec    func(*testing.T) consume.Record
		orders scriptedOrders
		ledger memoryLedger

		want                     ackKind
		marked                   bool
		ledgerReads, gets, wrote int
	}{
		{
			name: "a missing event id is parked before any store call",
			rec:  func(t *testing.T) consume.Record { return paymentRecord(t, "", paidSettlement("o-1")) },
			want: parked,
		},
		{
			name: "a broken payload is parked",
			rec: func(t *testing.T) consume.Record {
				return rawEnvelope(t, "evt-1", paymentSettledType, []byte{0xff, 0xff})
			},
			want: parked, ledgerReads: 1,
		},
		{
			name: "a missing order id is parked without an order read",
			rec:  func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("")) },
			want: parked, ledgerReads: 1,
		},
		{
			name: "a missing order id is parked whatever the payment status",
			rec: func(t *testing.T) consume.Record {
				return paymentRecord(t, "evt-1", &paymentv1.PaymentSettled{Status: paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED})
			},
			want: parked, ledgerReads: 1,
		},
		{
			name: "another event type is acknowledged without a ledger read",
			rec:  func(t *testing.T) consume.Record { return rawEnvelope(t, "", "platform.payment.v1.Other", nil) },
			want: acknowledged,
		},
		{
			name: "a failed payment changes no order and is processed",
			rec:  func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", failed) },
			want: acknowledged, marked: true, ledgerReads: 1,
		},
		{
			name:   "an unknown order is parked",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			orders: scriptedOrders{getErrs: []error{store.ErrOrderNotFound}},
			want:   parked, ledgerReads: 1, gets: 1,
		},
		{
			name:   "an unreadable order is retried",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			orders: scriptedOrders{getErrs: []error{errStoreDown}},
			want:   retried, ledgerReads: 1, gets: 1,
		},
		{
			name:   "an order that vanished before the write is parked",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			orders: scriptedOrders{writeErr: store.ErrOrderNotFound},
			want:   parked, ledgerReads: 1, gets: 1, wrote: 1,
		},
		{
			name:   "a failed status write is retried",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			orders: scriptedOrders{writeErr: errStoreDown},
			want:   retried, ledgerReads: 1, gets: 1, wrote: 1,
		},
		{
			name:   "a lost write whose order cannot be read again is retried",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			orders: scriptedOrders{writeErr: store.ErrStatusConflict, getErrs: []error{nil, errStoreDown}},
			want:   retried, ledgerReads: 1, gets: 2, wrote: 1,
		},
		{
			name:   "an unreadable ledger is retried without an order call",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			ledger: memoryLedger{readErr: errStoreDown},
			want:   retried, ledgerReads: 1,
		},
		{
			name:   "a failed ledger write is retried",
			rec:    func(t *testing.T) consume.Record { return paymentRecord(t, "evt-1", paidSettlement("o-1")) },
			ledger: memoryLedger{writeErr: errStoreDown},
			want:   retried, ledgerReads: 1, gets: 1, wrote: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orders, ledger := tc.orders, tc.ledger
			orders.order = store.Order{ID: "o-1", Status: store.OrderStatusPending}
			h := events.NewPaymentHandler(&orders, &ledger, quietLogger())

			err := h.Handle(context.Background(), tc.rec(t))

			if got := ackOf(err); got != tc.want {
				t.Fatalf("record was %s (%v), want %s", got, err, tc.want)
			}
			if marked := slices.Equal(ledger.marked, []string{paymentConsumerName + "/evt-1"}); marked != tc.marked {
				t.Errorf("processed events = %v, want marked %v", ledger.marked, tc.marked)
			}
			if ledger.reads != tc.ledgerReads || orders.gets != tc.gets || orders.writes != tc.wrote {
				t.Errorf("ledger reads %d, order reads %d, status writes %d; want %d, %d, %d",
					ledger.reads, orders.gets, orders.writes, tc.ledgerReads, tc.gets, tc.wrote)
			}
		})
	}
}

func TestPaymentIsProcessedWhenOnlyTheVoucherStateClearFails(t *testing.T) {
	orders := &scriptedOrders{
		order:    store.Order{ID: "o-1", Status: store.OrderStatusPending, VoucherCode: "SHOPA"},
		clearErr: errStoreDown,
	}
	ledger, promo := &memoryLedger{}, &committer{}
	h := events.NewPaymentHandler(orders, ledger, quietLogger(), events.WithVoucherCommitter(promo))

	if err := h.Handle(context.Background(), paymentRecord(t, "evt-1", paidSettlement("o-1"))); err != nil {
		t.Fatalf("err = %v, want the settlement acknowledged", err)
	}
	if !slices.Equal(promo.committed, []string{"o-1"}) || orders.clears != 1 {
		t.Fatalf("commits %v, clears %d; want one commit of o-1 and one clear", promo.committed, orders.clears)
	}
	if !slices.Equal(ledger.marked, []string{paymentConsumerName + "/evt-1"}) {
		t.Fatalf("processed events = %v, want evt-1", ledger.marked)
	}
}
