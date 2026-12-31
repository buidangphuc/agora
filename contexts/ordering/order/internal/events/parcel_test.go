package events_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	parcelType     = "platform.logistics.v1.ParcelMoved"
	parcelConsumer = "order.logistics"
	parcelCode     = "AG0000000001"
)

var parcelAt = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

type parcelFake struct {
	mu     sync.Mutex
	orders map[string]store.Order

	getErr, markErr, endErr error
	getFails                int
	failEnd                 map[string]error
	afterGet                func(o *store.Order)
	stuck                   bool

	gets   int
	writes []string
}

func newParcelFake(orders ...store.Order) *parcelFake {
	f := &parcelFake{orders: map[string]store.Order{}}
	for _, o := range orders {
		f.orders[o.ID] = o
	}
	return f
}

func (f *parcelFake) GetOrder(_ context.Context, id string) (store.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	if f.getFails > 0 {
		f.getFails--
		return store.Order{}, errStoreDown
	}
	if f.getErr != nil {
		return store.Order{}, f.getErr
	}
	o, ok := f.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	if f.afterGet != nil {
		changed := o
		f.afterGet(&changed)
		f.afterGet = nil
		f.orders[id] = changed
	}
	return o, nil
}

func (f *parcelFake) MarkDelivered(_ context.Context, id, code string, at time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.markErr != nil {
		return false, f.markErr
	}
	o := f.orders[id]
	if f.stuck || o.TrackingNumber != code || o.DeliveredAt != nil ||
		(o.Status != store.OrderStatusShipped && o.Status != store.OrderStatusCompleted) {
		return false, nil
	}
	o.DeliveredAt = &at
	f.orders[id] = o
	f.writes = append(f.writes, fmt.Sprintf("deliver %s %s", id, at.Format(time.RFC3339)))
	return true, nil
}

func (f *parcelFake) EndByParcel(_ context.Context, id, code string, reason orderv1.CancelReason) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failEnd[id]; err != nil {
		return err
	}
	if f.endErr != nil {
		return f.endErr
	}
	o := f.orders[id]
	if f.stuck || o.TrackingNumber != code || o.Status != store.OrderStatusShipped || o.DeliveredAt != nil {
		return order.ErrInvalidStatus
	}
	o.Status, o.CancelReason = store.OrderStatusCancelled, int32(reason)
	f.orders[id] = o
	f.writes = append(f.writes, fmt.Sprintf("end %s %s", id, reason))
	return nil
}

func (f *parcelFake) order(id string) store.Order {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.orders[id]
}

func (f *parcelFake) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.writes...)
}

func shippedOrder(id string) store.Order {
	return store.Order{ID: id, BuyerID: "buyer-1", SellerID: "seller-1", Status: store.OrderStatusShipped, TrackingNumber: parcelCode}
}

func moved(orderID string, state logisticsv1.ParcelState) *logisticsv1.ParcelMoved {
	return &logisticsv1.ParcelMoved{
		Code: parcelCode, Direction: logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
		OrderId: orderID, BuyerId: "buyer-1", SellerId: "seller-1",
		State: state, OccurredAt: timestamppb.New(parcelAt),
	}
}

func parcelRecord(t *testing.T, eventID string, m *logisticsv1.ParcelMoved) consume.Record {
	t.Helper()
	payload, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return rawEnvelope(t, eventID, parcelType, payload)
}

func handleParcel(f *parcelFake, ledger *memoryLedger, rec consume.Record) error {
	return events.NewParcelHandler(f, f, ledger, slog.New(slog.DiscardHandler)).Handle(context.Background(), rec)
}

func TestParcelStatesMoveAnOrderByTheTable(t *testing.T) {
	const (
		nothing = "nothing"
		deliver = "deliver"
		end     = "end"
		refuse  = "refuse"
	)
	done := parcelAt.Add(-time.Hour)
	reasons := map[logisticsv1.ParcelState]orderv1.CancelReason{
		logisticsv1.ParcelState_PARCEL_STATE_RETURNED:  orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED,
		logisticsv1.ParcelState_PARCEL_STATE_CANCELLED: orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED,
		logisticsv1.ParcelState_PARCEL_STATE_LOST:      orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		logisticsv1.ParcelState_PARCEL_STATE_DAMAGED:   orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
	}
	cancelled := func(reason orderv1.CancelReason) func(*store.Order) {
		return func(o *store.Order) { o.Status, o.CancelReason = store.OrderStatusCancelled, int32(reason) }
	}
	orders := map[string]func(*store.Order){
		"shipped":             func(*store.Order) {},
		"shipped delivered":   func(o *store.Order) { o.DeliveredAt = &done },
		"completed":           func(o *store.Order) { o.Status = store.OrderStatusCompleted },
		"completed delivered": func(o *store.Order) { o.Status, o.DeliveredAt = store.OrderStatusCompleted, &done },
		"cancelled returned":  cancelled(orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED),
		"cancelled pickup":    cancelled(orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED),
		"cancelled lost":      cancelled(orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST),
		"cancelled damaged":   cancelled(orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED),
		"cancelled by staff":  cancelled(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL),
		"pending":             func(o *store.Order) { o.Status = store.OrderStatusPending },
		"paid":                func(o *store.Order) { o.Status = store.OrderStatusPaid },
	}
	for name, shape := range orders {
		for number := 1; number <= 11; number++ {
			state := logisticsv1.ParcelState(number)
			o := shippedOrder("o-1")
			shape(&o)
			reason, ends := reasons[state]
			want := nothing
			switch {
			case state == logisticsv1.ParcelState_PARCEL_STATE_DELIVERED:
				switch o.Status {
				case store.OrderStatusShipped, store.OrderStatusCompleted:
					if o.DeliveredAt == nil {
						want = deliver
					}
				default:
					want = refuse
				}
			case ends:
				switch {
				case o.Status == store.OrderStatusShipped && o.DeliveredAt == nil:
					want = end
				case o.Status == store.OrderStatusCancelled && o.CancelReason == int32(reason):
				default:
					want = refuse
				}
			}
			final := state == logisticsv1.ParcelState_PARCEL_STATE_DELIVERED || ends

			t.Run(name+"/"+state.String(), func(t *testing.T) {
				f, ledger := newParcelFake(o), &memoryLedger{}
				wantAck := acknowledged
				var wantWrites []string
				switch want {
				case refuse:
					wantAck = parked
				case deliver:
					wantWrites = []string{"deliver o-1 " + parcelAt.Format(time.RFC3339)}
				case end:
					wantWrites = []string{"end o-1 " + reason.String()}
				}
				for _, eventID := range []string{"evt-1", "evt-1", "evt-2"} {
					err := handleParcel(f, ledger, parcelRecord(t, eventID, moved("o-1", state)))
					if got := ackOf(err); got != wantAck {
						t.Fatalf("%s was %s (%v), want %s", eventID, got, err, wantAck)
					}
					if got := f.written(); fmt.Sprint(got) != fmt.Sprint(wantWrites) {
						t.Fatalf("after %s writes = %v, want %v", eventID, got, wantWrites)
					}
				}
				wantMarked := 0
				if final && want != refuse {
					wantMarked = 2
				}
				if len(ledger.marked) != wantMarked {
					t.Errorf("processed events = %v, want %d", ledger.marked, wantMarked)
				}
				if !final && (f.gets != 0 || ledger.reads != 0) {
					t.Errorf("order reads %d, ledger reads %d; want none", f.gets, ledger.reads)
				}
			})
		}
	}
}

func TestAParcelToTheShopChangesNothing(t *testing.T) {
	for _, direction := range []logisticsv1.ParcelDirection{
		logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_SHOP, logisticsv1.ParcelDirection_PARCEL_DIRECTION_UNSPECIFIED,
	} {
		f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
		m := moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)
		m.Direction = direction
		if err := handleParcel(f, ledger, parcelRecord(t, "evt-1", m)); err != nil {
			t.Fatalf("%s: %v", direction, err)
		}
		if f.gets != 0 || len(f.written()) != 0 || ledger.reads != 0 || len(ledger.marked) != 0 {
			t.Errorf("%s: gets %d, writes %v, ledger %+v; want nothing touched", direction, f.gets, f.written(), ledger)
		}
	}
}

func TestAnUnknownStateIsAcknowledgedWithAWarning(t *testing.T) {
	for _, state := range []logisticsv1.ParcelState{logisticsv1.ParcelState_PARCEL_STATE_UNSPECIFIED, 99} {
		logger, logs := captureLogs(t)
		f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
		h := events.NewParcelHandler(f, f, ledger, logger)
		if err := h.Handle(context.Background(), parcelRecord(t, "evt-1", moved("o-1", state))); err != nil {
			t.Fatalf("state %d: %v", state, err)
		}
		if f.gets != 0 || ledger.reads != 0 || len(ledger.marked) != 0 {
			t.Errorf("state %d: gets %d, ledger %+v; want nothing touched", state, f.gets, ledger)
		}
		if !strings.Contains(logs.String(), "level=WARN") {
			t.Errorf("state %d logged %q, want a warning", state, logs.String())
		}
	}
}

func TestAParcelOfAnotherCodeIsRefused(t *testing.T) {
	for _, state := range []logisticsv1.ParcelState{
		logisticsv1.ParcelState_PARCEL_STATE_DELIVERED, logisticsv1.ParcelState_PARCEL_STATE_LOST,
	} {
		f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
		m := moved("o-1", state)
		m.Code = "AG0000000002"
		if got := ackOf(handleParcel(f, ledger, parcelRecord(t, "evt-1", m))); got != parked {
			t.Fatalf("%s was %s, want parked", state, got)
		}
		if len(f.written()) != 0 || len(ledger.marked) != 0 {
			t.Errorf("writes %v, processed %v; want none", f.written(), ledger.marked)
		}
	}
}

func TestAnUnreadableParcelEventIsRefused(t *testing.T) {
	record := func(change func(*logisticsv1.ParcelMoved)) func(*testing.T) consume.Record {
		return func(t *testing.T) consume.Record {
			m := moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)
			change(m)
			return parcelRecord(t, "evt-1", m)
		}
	}
	for name, rec := range map[string]func(*testing.T) consume.Record{
		"a broken envelope": func(*testing.T) consume.Record { return consume.Record{Value: []byte{0xff, 0xff}} },
		"a broken payload": func(t *testing.T) consume.Record {
			return rawEnvelope(t, "evt-1", parcelType, []byte{0xff, 0xff})
		},
		"no event id": func(t *testing.T) consume.Record {
			return parcelRecord(t, "", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED))
		},
		"no order id":                record(func(m *logisticsv1.ParcelMoved) { m.OrderId = "" }),
		"no code":                    record(func(m *logisticsv1.ParcelMoved) { m.Code = "" }),
		"delivered without a time":   record(func(m *logisticsv1.ParcelMoved) { m.OccurredAt = nil }),
		"an order that is not there": record(func(m *logisticsv1.ParcelMoved) { m.OrderId = "o-9" }),
	} {
		t.Run(name, func(t *testing.T) {
			f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
			if got := ackOf(handleParcel(f, ledger, rec(t))); got != parked {
				t.Fatalf("record was %s, want parked", got)
			}
			if len(f.written()) != 0 || len(ledger.marked) != 0 {
				t.Errorf("writes %v, processed %v; want none", f.written(), ledger.marked)
			}
		})
	}
	f, ledger := newParcelFake(), &memoryLedger{}
	if err := handleParcel(f, ledger, rawEnvelope(t, "", "platform.logistics.v1.Other", nil)); err != nil || ledger.reads != 0 {
		t.Fatalf("another event type: %v, ledger reads %d; want acknowledged without a read", err, ledger.reads)
	}
}

func TestAnErasedBuyerDoesNotStopTheParcel(t *testing.T) {
	f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
	m := moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)
	m.BuyerId, m.SellerId = "erased:5f2a", "erased:9c1b"
	if err := handleParcel(f, ledger, parcelRecord(t, "evt-1", m)); err != nil {
		t.Fatal(err)
	}
	if f.order("o-1").DeliveredAt == nil {
		t.Fatal("the order is not delivered")
	}
}

func TestALostRaceIsDecidedAgain(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state logisticsv1.ParcelState
		race  func(*store.Order)
		want  ackKind
	}{
		{
			name: "delivered by another write", state: logisticsv1.ParcelState_PARCEL_STATE_DELIVERED,
			race: func(o *store.Order) { o.Status, o.DeliveredAt = store.OrderStatusCompleted, &parcelAt },
			want: acknowledged,
		},
		{
			name: "cancelled for the same reason", state: logisticsv1.ParcelState_PARCEL_STATE_RETURNED,
			race: func(o *store.Order) {
				o.Status, o.CancelReason = store.OrderStatusCancelled, int32(orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED)
			},
			want: acknowledged,
		},
		{
			name: "completed before the end", state: logisticsv1.ParcelState_PARCEL_STATE_LOST,
			race: func(o *store.Order) { o.Status = store.OrderStatusCompleted },
			want: parked,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
			f.afterGet = tc.race
			err := handleParcel(f, ledger, parcelRecord(t, "evt-1", moved("o-1", tc.state)))
			if got := ackOf(err); got != tc.want {
				t.Fatalf("event was %s (%v), want %s", got, err, tc.want)
			}
			if f.gets != 2 || len(f.written()) != 0 {
				t.Errorf("order reads %d, writes %v; want 2 reads and no write", f.gets, f.written())
			}
		})
	}
	for _, state := range []logisticsv1.ParcelState{
		logisticsv1.ParcelState_PARCEL_STATE_DELIVERED, logisticsv1.ParcelState_PARCEL_STATE_DAMAGED,
	} {
		t.Run("a conflict that never ends/"+state.String(), func(t *testing.T) {
			f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
			f.stuck = true
			if got := ackOf(handleParcel(f, ledger, parcelRecord(t, "evt-1", moved("o-1", state)))); got != parked {
				t.Fatalf("event was %s, want parked", got)
			}
			if f.gets != 3 {
				t.Errorf("order reads = %d, want 3", f.gets)
			}
		})
	}
}

func TestOnlyAnOutageIsTriedAgain(t *testing.T) {
	refused := []error{
		&pgconn.PgError{Code: "22001"}, &pgconn.PgError{Code: "23514"}, &pgconn.PgError{Code: "54000"},
		fmt.Errorf("undo of order %q: %w", "o-1", store.ErrUndoImpossible),
	}
	outages := []error{
		&pgconn.PgError{Code: "08006"}, &pgconn.PgError{Code: "57P01"}, &pgconn.PgError{Code: "40001"},
		context.DeadlineExceeded, errors.New("unknown"),
	}
	for want, list := range map[ackKind][]error{parked: refused, retried: outages} {
		for _, cause := range list {
			for name, fail := range map[string]func(*parcelFake) logisticsv1.ParcelState{
				"read": func(f *parcelFake) logisticsv1.ParcelState {
					f.getErr = fmt.Errorf("get: %w", cause)
					return logisticsv1.ParcelState_PARCEL_STATE_LOST
				},
				"delivery": func(f *parcelFake) logisticsv1.ParcelState {
					f.markErr = fmt.Errorf("mark: %w", cause)
					return logisticsv1.ParcelState_PARCEL_STATE_DELIVERED
				},
				"end": func(f *parcelFake) logisticsv1.ParcelState {
					f.endErr = fmt.Errorf("end: %w", cause)
					return logisticsv1.ParcelState_PARCEL_STATE_LOST
				},
			} {
				f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
				state := fail(f)
				err := handleParcel(f, ledger, parcelRecord(t, "evt-1", moved("o-1", state)))
				if got := ackOf(err); got != want || !errors.Is(err, cause) {
					t.Errorf("%s failing with %v was %s (%v), want %s with the cause kept", name, cause, got, err, want)
				}
				if len(ledger.marked) != 0 {
					t.Errorf("%s failing with %v marked %v", name, cause, ledger.marked)
				}
			}
		}
	}
	f := newParcelFake(shippedOrder("o-1"))
	f.endErr = store.ErrOrderNotFound
	if got := ackOf(handleParcel(f, &memoryLedger{}, parcelRecord(t, "evt-1", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_LOST)))); got != parked {
		t.Errorf("an order that vanished before the end was %s, want parked", got)
	}
	for name, ledger := range map[string]*memoryLedger{"read": {readErr: errStoreDown}, "write": {writeErr: errStoreDown}} {
		err := handleParcel(newParcelFake(shippedOrder("o-1")), ledger, parcelRecord(t, "evt-1", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)))
		if got := ackOf(err); got != retried {
			t.Errorf("a failed ledger %s was %s (%v), want retried", name, got, err)
		}
	}
}
