package events_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	disputeType = "platform.engagement.v1.DisputeChanged"
	orderTotal  = int64(1000000)
)

type dAudit struct {
	mu     sync.Mutex
	calls  []auditx.Event
	times  []time.Time
	failN  int
	err    error
	during func()
}

func (a *dAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.mu.Lock()
	a.calls = append(a.calls, ev)
	a.times = append(a.times, time.Now())
	n := len(a.calls)
	failN, err, during := a.failN, a.err, a.during
	a.mu.Unlock()
	if during != nil {
		during()
	}
	if failN > 0 {
		if n <= failN {
			return errors.New("audit unreachable")
		}
		return nil
	}
	return err
}

func (a *dAudit) n() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

func (a *dAudit) gaps() []time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []time.Duration
	for i := 1; i < len(a.times); i++ {
		out = append(out, a.times[i].Sub(a.times[i-1]))
	}
	return out
}

type dReturns struct {
	*store.PostgresReturnRepository
	mu         sync.Mutex
	rulings    int
	beforeRule func(id string)
}

func (r *dReturns) RuleReturn(ctx context.Context, ruling store.Ruling, now time.Time) (store.OrderReturn, bool, error) {
	r.mu.Lock()
	r.rulings++
	hook := r.beforeRule
	r.mu.Unlock()
	if hook != nil {
		hook(ruling.ReturnID)
	}
	return r.PostgresReturnRepository.RuleReturn(ctx, ruling, now)
}

type dEnv struct {
	t       *testing.T
	rig     *rig
	returns *dReturns
	audit   *dAudit
	h       *events.DisputeHandler
}

func newDEnv(t *testing.T) *dEnv {
	t.Helper()
	r := newRig(t)
	e := &dEnv{t: t, rig: r, returns: &dReturns{PostgresReturnRepository: r.returns}, audit: &dAudit{}}
	h, err := events.NewDisputeHandler(e.returns, auditx.NewGate(e.audit, quietLogger()), r.pool, quietLogger())
	if err != nil {
		t.Fatalf("NewDisputeHandler: %v", err)
	}
	e.h = h
	return e
}

func (e *dEnv) order(id string, paidOnline bool) {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.rig.orders.CreateOrder(ctx, store.Order{Items: oneLine(orderTotal), ID: id, BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: orderTotal}); err != nil {
		e.t.Fatal(err)
	}
	from := store.OrderStatusPending
	if paidOnline {
		e.rig.pay(id)
		from = store.OrderStatusPaid
	}
	if _, err := e.rig.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusShipped, []store.OrderStatus{from}, "TRK-"+id); err != nil {
		e.t.Fatal(err)
	}
}

func (e *dEnv) ret(id, orderID string, amount int64, st store.ReturnStatus) {
	e.t.Helper()
	if _, err := e.returns.CreateReturn(context.Background(), store.OrderReturn{
		ID: id, OrderID: orderID, BuyerID: "buyer-1", SellerID: "seller-1", Reason: "broken", RefundAmount: amount, Status: st,
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *dEnv) status(id string) store.ReturnStatus {
	e.t.Helper()
	r, err := e.returns.GetReturn(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return r.Status
}

func (e *dEnv) outboxTotal() int {
	e.t.Helper()
	return len(e.refunds())
}

func (e *dEnv) refunds() []*orderv1.UndoDecided {
	e.t.Helper()
	rows, err := e.rig.pool.Query(context.Background(),
		`SELECT payload FROM order_outbox_events WHERE event_type = $1 ORDER BY seq`, events.UndoDecidedEventType)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []*orderv1.UndoDecided
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			e.t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(payload, &env); err != nil {
			e.t.Fatal(err)
		}
		var ev orderv1.UndoDecided
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			e.t.Fatal(err)
		}
		if ev.GetKind() == orderv1.UndoKind_UNDO_KIND_RETURN && ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
			out = append(out, &ev)
		}
	}
	return out
}

func (e *dEnv) refundRows(returnID string) []*orderv1.UndoDecided {
	e.t.Helper()
	var out []*orderv1.UndoDecided
	for _, ev := range e.refunds() {
		if ev.GetReturnId() == returnID {
			out = append(out, ev)
		}
	}
	return out
}

func (e *dEnv) processed(eventID string) bool {
	e.t.Helper()
	return e.rig.processedRows(disputeConsumerName, eventID) > 0
}

type dEvt struct {
	eventID, disputeID, orderID, returnID, resolver string
	status                                          engagementv1.DisputeStatus
	ruling                                          engagementv1.DisputeRuling
	version                                         int32
	award                                           int64
	whole                                           bool
}

func buyerFavour(eventID, returnID, orderID string) dEvt {
	return dEvt{
		eventID: eventID, disputeID: "d-" + strings.TrimPrefix(returnID, "r-"), orderID: orderID, returnID: returnID, resolver: "admin-1",
		version: 1, award: 1, whole: true,
		status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED,
		ruling: engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR,
	}
}

func (d dEvt) changed() *engagementv1.DisputeChanged {
	return &engagementv1.DisputeChanged{
		DisputeId: d.disputeID, OrderId: d.orderID, ReturnId: d.returnID,
		Status: d.status, Ruling: d.ruling, ResolverId: d.resolver,
		Version: d.version, AwardedValue: d.award, WholeAward: d.whole, ChangedAt: timestamppb.Now(),
	}
}

func announced(eventID, returnID, orderID string) dEvt {
	d := buyerFavour(eventID, returnID, orderID)
	d.status, d.ruling, d.resolver, d.award, d.whole = engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN, 0, "", 0, false
	return d
}

func (e *dEnv) hold(returnID string) store.DisputeHold {
	e.t.Helper()
	r, err := e.returns.GetReturn(context.Background(), returnID)
	require.NoError(e.t, err)
	require.Len(e.t, r.Holds, 1)
	return r.Holds[0]
}

func (d dEvt) raw(t *testing.T) []byte {
	t.Helper()
	payload, err := proto.Marshal(d.changed())
	if err != nil {
		t.Fatal(err)
	}
	b, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: d.eventID, Type: disputeType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (d dEvt) record(t *testing.T) consume.Record {
	t.Helper()
	return consume.Record{Topic: "engagement.events", Key: []byte(d.disputeID), Value: d.raw(t)}
}

func (e *dEnv) handle(d dEvt) error {
	return e.h.Handle(context.Background(), d.record(e.t))
}

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func mustPermanent(t *testing.T, err error) {
	t.Helper()
	if err == nil || !errors.Is(err, events.ErrPermanent) {
		t.Fatalf("expected error wrapping ErrPermanent, got %v", err)
	}
}

func mustTransient(t *testing.T, err error) {
	t.Helper()
	if err == nil || errors.Is(err, events.ErrPermanent) {
		t.Fatalf("expected non-permanent error, got %v", err)
	}
}

func (e *dEnv) wantNothingMoved(returnID string, want store.ReturnStatus) {
	e.t.Helper()
	if got := e.status(returnID); got != want {
		e.t.Fatalf("return status = %d, want %d", got, want)
	}
	if n := e.audit.n(); n != 0 {
		e.t.Fatalf("audit calls = %d, want 0", n)
	}
	if n := e.outboxTotal(); n != 0 {
		e.t.Fatalf("outbox rows = %d, want 0", n)
	}
}

// Scenario: A nil audit gate is refused at construction
func TestNewDisputeHandlerRefusesNilGate(t *testing.T) {
	r := newRig(t)
	h, err := events.NewDisputeHandler(r.returns, nil, r.pool, quietLogger())
	if err == nil {
		t.Fatal("NewDisputeHandler must refuse a nil audit gate")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "gate") {
		t.Fatalf("error %q must name the gate", err)
	}
	if h != nil {
		t.Fatal("no handler may be returned with the error")
	}
}

// Scenario: Dispute refund: Rejected return of an online-paid order is refunded
func TestDisputeBuyerFavourRejectedReturnRefunded(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	rows := e.refundRows("r-1")
	if len(rows) != 1 || rows[0].GetValue() != 400000 {
		t.Fatalf("refund rows = %+v, want exactly one of 400000", rows)
	}
	if !e.processed("evt-1") {
		t.Fatal("event id not recorded as processed after the effect")
	}
}

// Scenario: Dispute refund: Pending escalated return of an online-paid order is refunded
func TestDisputeBuyerFavourPendingReturnRefunded(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 250000, store.ReturnStatusPending)

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
}

// Scenario: Dispute refund: Already approved return is refunded without a second approval
func TestDisputeBuyerFavourApprovedReturnRefunded(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 300000, store.ReturnStatusApproved)

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
	if e.returns.rulings != 1 {
		t.Fatalf("RuleReturn called %d times", e.returns.rulings)
	}
}

// Scenario: Dispute refund: The cash of a ruled return is owed by ruling
func TestDisputeBuyerFavourCashIsOwedByRuling(t *testing.T) {
	for name, from := range map[string]store.ReturnStatus{
		"pending": store.ReturnStatusPending, "approved": store.ReturnStatusApproved, "rejected": store.ReturnStatusRejected,
	} {
		t.Run(name, func(t *testing.T) {
			e := newDEnv(t)
			e.order("o-1", false)
			e.ret("r-1", "o-1", 400000, from)

			mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

			got, err := e.returns.GetReturn(context.Background(), "r-1")
			if err != nil || got.Status != store.ReturnStatusRefundDecided || got.Undo == nil ||
				got.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED {
				t.Fatalf("return = %+v, %v, want cash owed by ruling", got, err)
			}
			if rows := e.refundRows("r-1"); len(rows) != 0 {
				t.Fatalf("refund rows = %d, want 0 for COD", len(rows))
			}
			if e.audit.n() != 1 {
				t.Fatalf("COD change must still be audited once, got %d", e.audit.n())
			}
		})
	}
}

// Scenario: Dispute refund: A ruling for the seller changes nothing
func TestARulingForTheSellerChangesNothing(t *testing.T) {
	e := newDEnv(t)
	for _, tc := range []struct {
		name    string
		from    store.ReturnStatus
		decided bool
	}{{"1", store.ReturnStatusPending, false}, {"2", store.ReturnStatusApproved, false}, {"3", store.ReturnStatusApproved, true}} {
		orderID, returnID := "o-"+tc.name, "r-"+tc.name
		e.order(orderID, true)
		e.ret(returnID, orderID, 400000, tc.from)
		want, undos := tc.from, 0
		if tc.decided {
			_, err := e.returns.RefundReturn(context.Background(), returnID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
			require.NoError(t, err)
			want, undos = store.ReturnStatusRefundDecided, 1
		}
		seller := buyerFavour("evt-seller-"+tc.name, returnID, orderID)
		seller.ruling, seller.award, seller.whole = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR, 0, false
		rejected := announced("evt-rejected-"+tc.name, returnID, orderID)
		rejected.status, rejected.resolver, rejected.version = engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED, "admin-1", 2

		mustOK(t, e.handle(seller))
		mustOK(t, e.handle(rejected))

		assert.Equal(t, want, e.status(returnID))
		assert.Len(t, e.refundRows(returnID), undos)
	}
	assert.Zero(t, e.audit.n())
}

// Scenario: Dispute refund: Return already refunded is left unchanged
func TestDisputeBuyerFavourAlreadyRefundedNoop(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusApproved)
	if _, err := e.returns.RefundReturn(context.Background(), "r-1", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
	if e.audit.n() != 0 {
		t.Fatalf("audit calls = %d, want 0", e.audit.n())
	}
}

func TestDisputeBuyerFavourDecidedCashNoop(t *testing.T) {
	for stored, state := range map[string]orderv1.UndoMoneyState{
		"seller_owes_ruled": orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
		"cash_done":         orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
		"cash_closed":       orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED,
	} {
		t.Run(stored, func(t *testing.T) {
			e := newDEnv(t)
			ctx := context.Background()
			e.order("o-1", false)
			e.ret("r-1", "o-1", 400000, store.ReturnStatusApproved)
			_, err := e.returns.RefundReturn(ctx, "r-1", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
			require.NoError(t, err)
			mustOK(t, e.handle(announced("evt-open", "r-1", "o-1")))
			_, err = e.rig.pool.Exec(ctx, `UPDATE order_undos SET money_state = $1 WHERE return_id = 'r-1'`, stored)
			require.NoError(t, err)
			before := e.rig.count(`SELECT count(*) FROM order_outbox_events`)
			ruled := buyerFavour("evt-1", "r-1", "o-1")
			ruled.version = 2

			mustOK(t, e.handle(ruled))

			got, err := e.returns.GetReturn(ctx, "r-1")
			require.NoError(t, err)
			require.NotNil(t, got.Undo)
			assert.Equal(t, state, got.Undo.MoneyState)
			assert.NotNil(t, e.hold("r-1").ClosedAt)
			assert.Zero(t, e.audit.n())
			assert.Equal(t, before, e.rig.count(`SELECT count(*) FROM order_outbox_events`))
			assert.True(t, e.processed("evt-1"))
		})
	}
}

// Scenario: The announcement waits for nobody
func TestAnAnnouncementNeedsNoAudit(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	e.audit.err = errors.New("audit unreachable")

	mustOK(t, e.handle(announced("evt-1", "r-1", "o-1")))

	assert.NotNil(t, e.hold("r-1").ConfirmedAt)
	assert.Zero(t, e.audit.n())
	assert.True(t, e.processed("evt-1"))
}

func TestAnAnnouncementOfTheDisputeOfAnotherReturnIsParked(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.order("o-2", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	e.ret("r-2", "o-2", 400000, store.ReturnStatusRejected)
	mustOK(t, e.handle(announced("evt-1", "r-1", "o-1")))
	again := announced("evt-2", "r-2", "o-2")
	again.disputeID = "d-1"

	mustPermanent(t, e.handle(again))
	ruled := buyerFavour("evt-3", "r-2", "o-2")
	ruled.disputeID = "d-1"
	mustPermanent(t, e.handle(ruled))

	assert.Equal(t, store.ReturnStatusRejected, e.status("r-2"))
	assert.Empty(t, e.refundRows("r-2"))
}

// Scenario: The dispute audit event names the resolving admin
func TestDisputeRefundWritesAuditBeforeChange(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	var statusAtAudit store.ReturnStatus
	var rowsAtAudit int
	e.audit.during = func() {
		r, _ := e.returns.GetReturn(context.Background(), "r-1")
		statusAtAudit = r.Status
		rowsAtAudit = e.outboxTotal()
	}
	d := buyerFavour("evt-1", "r-1", "o-1")
	d.resolver, d.award, d.whole = "admin-9", 300000, false

	mustOK(t, e.handle(d))

	if e.audit.n() != 1 {
		t.Fatalf("audit calls = %d, want exactly 1", e.audit.n())
	}
	if statusAtAudit != store.ReturnStatusRejected || rowsAtAudit != 0 {
		t.Fatalf("audit must precede the first change: status=%d outboxRows=%d", statusAtAudit, rowsAtAudit)
	}
	c := e.audit.calls[0]
	if c.ActorID != "admin-9" || c.Action != "return.dispute_refund" || c.TargetType != "return_request" || c.TargetID != "r-1" {
		t.Fatalf("unexpected audit event %+v", c)
	}
	want := map[string]string{
		"order_id":      "o-1",
		"dispute_id":    "d-1",
		"ruling":        "DISPUTE_RULING_BUYER_FAVOUR",
		"from_status":   "RETURN_STATUS_REJECTED",
		"awarded_value": "300000",
	}
	for k, v := range want {
		if c.Metadata[k] != v {
			t.Fatalf("metadata[%s] = %q, want %q (all: %v)", k, c.Metadata[k], v, c.Metadata)
		}
	}
}

// Scenario: Dispute refund: Audit unavailable leaves the return unchanged
func TestDisputeRefundAuditDownNoChangeRetried(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	e.audit.err = errors.New("audit unreachable")

	err := e.handle(buyerFavour("evt-1", "r-1", "o-1"))

	mustTransient(t, err)
	if got := e.status("r-1"); got != store.ReturnStatusRejected {
		t.Fatalf("status = %d, want REJECTED", got)
	}
	if n := e.outboxTotal(); n != 0 {
		t.Fatalf("outbox rows = %d, want 0", n)
	}
	if e.processed("evt-1") {
		t.Fatal("event id must not be marked processed")
	}
}

// Scenario: Dispute refund: Event without resolver is a permanent error
func TestDisputeRefundMissingResolverPermanent(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	d := buyerFavour("evt-1", "r-1", "o-1")
	d.resolver = ""
	empty := buyerFavour("evt-2", "r-1", "o-1")
	empty.award = 0

	mustPermanent(t, e.handle(d))
	mustPermanent(t, e.handle(empty))
	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

// Scenario: A return that no longer fits the order is parked at once
func TestDisputeRefundNoRemainderDeadLettered(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-other", "o-1", orderTotal, store.ReturnStatusApproved)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	_, err := e.returns.RefundReturn(context.Background(), "r-other", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	require.NoError(t, err)

	mustPermanent(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRejected {
		t.Fatalf("status = %d, want REJECTED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 0 {
		t.Fatalf("refund rows = %d, want 0", len(rows))
	}
	assert.Equal(t, store.HoldRuledForBuyer, e.hold("r-1").End)
}

// Scenario: Dispute refund: Seller-favour ruling moves no return and no money
func TestDisputeSellerFavourNoop(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	d := buyerFavour("evt-1", "r-1", "o-1")
	d.ruling = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR

	mustOK(t, e.handle(d))
	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

// Scenario: Dispute refund: Rejected dispute moves no return and no money
func TestDisputeRejectedStatusNoop(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	d := buyerFavour("evt-1", "r-1", "o-1")
	d.status = engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED

	mustOK(t, e.handle(d))
	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

// Scenario: Dispute refund: Dispute without a return is ignored
func TestDisputeNoReturnIdNoop(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)

	mustPermanent(t, e.handle(buyerFavour("evt-1", "", "o-1")))
	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

// Scenario: Dispute refund: Other event types are ignored
func TestDisputeConsumerIgnoresOtherTypes(t *testing.T) {
	e := newDEnv(t)
	for _, kind := range []string{"platform.engagement.v1.ReviewCreated", "platform.engagement.v1.DisputeResolved"} {
		value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-x", Type: kind, Payload: []byte{0x0a, 0x01, 0x78}})
		if err != nil {
			t.Fatal(err)
		}

		mustOK(t, e.h.Handle(context.Background(), consume.Record{Topic: "engagement.events", Key: []byte("k"), Value: value}))
	}

	if e.processed("evt-x") {
		t.Fatal("an ignored type must not write a dedupe row")
	}
	if e.audit.n() != 0 {
		t.Fatalf("audit calls = %d, want 0", e.audit.n())
	}
}

// Scenario: A redelivered dispute event refunds once
func TestDisputeRedeliveryRefundsOnce(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusApproved)
	d := buyerFavour("evt-1", "r-1", "o-1")

	mustOK(t, e.handle(d))
	mustOK(t, e.handle(d))
	_, err := e.rig.pool.Exec(context.Background(), `DELETE FROM processed_events WHERE event_id = 'evt-1'`)
	require.NoError(t, err)
	mustOK(t, e.handle(d))
	require.Equal(t, 1, e.audit.n())

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("UndoDecided outbox rows = %d, want exactly 1", len(rows))
	}
	if n := e.rig.processedRows(disputeConsumerName, "evt-1"); n != 1 {
		t.Fatalf("processed_events rows for %s = %d, want exactly 1", disputeConsumerName, n)
	}
}

// Scenario: Dispute refund: Second ruling event on a refunded return is acknowledged
func TestDisputeSecondEventSameReturnRefundsOnce(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))
	mustOK(t, e.handle(buyerFavour("evt-2", "r-1", "o-1")))

	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
	if e.audit.n() != 1 {
		t.Fatalf("audit calls = %d, want 1 (none for the second event)", e.audit.n())
	}
	if !e.processed("evt-2") {
		t.Fatal("second event must be acknowledged and recorded")
	}
}

// Scenario: Dispute refund: Auto-approve winning the race does not fail the event
func TestDisputePendingCASLostContinues(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusPending)
	var once sync.Once
	e.returns.beforeRule = func(id string) {
		once.Do(func() {
			if _, err := e.returns.TransitionReturn(context.Background(), id, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
				t.Error(err)
			}
		})
	}

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
}

// Scenario: Dispute refund: Seller refund winning the race is acknowledged
func TestDisputeRefundCASLostAcknowledged(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusApproved)
	var once sync.Once
	e.returns.beforeRule = func(id string) {
		once.Do(func() {
			if _, err := e.returns.RefundReturn(context.Background(), id, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
				t.Error(err)
			}
		})
	}

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 {
		t.Fatalf("refund rows = %d, want 1", len(rows))
	}
	if !e.processed("evt-1") {
		t.Fatal("event must be acknowledged")
	}
}

// Scenario: Dispute refund: Unknown return is a permanent error
func TestDisputeUnknownReturnPermanent(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)

	mustPermanent(t, e.handle(buyerFavour("evt-1", "r-missing", "o-1")))
	if e.audit.n() != 0 {
		t.Fatalf("audit calls = %d, want 0", e.audit.n())
	}
}

// Scenario: Dispute refund: Malformed envelope is dead-lettered
func TestDisputeMalformedRecordPermanent(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)

	mustPermanent(t, e.h.Handle(context.Background(), consume.Record{Topic: "engagement.events", Key: []byte("d-1"), Value: []byte{0xff, 0xff, 0xff}}))

	badPayload, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-bad", Type: disputeType, Payload: []byte{0xff, 0xff}})
	if err != nil {
		t.Fatal(err)
	}
	mustPermanent(t, e.h.Handle(context.Background(), consume.Record{Topic: "engagement.events", Key: []byte("d-1"), Value: badPayload}))

	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

// Scenario: Dispute refund: Return linked to another order is refused
func TestDisputeOrderMismatchPermanent(t *testing.T) {
	e := newDEnv(t)
	e.order("o-1", true)
	e.order("o-2", true)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)

	mustPermanent(t, e.handle(buyerFavour("evt-1", "r-1", "o-2")))
	e.wantNothingMoved("r-1", store.ReturnStatusRejected)
}

func TestDisputeMovesAreInTheReturnTable(t *testing.T) {
	for name, from := range map[string]store.ReturnStatus{
		"pending": store.ReturnStatusPending, "approved": store.ReturnStatusApproved, "rejected": store.ReturnStatusRejected,
	} {
		t.Run(name, func(t *testing.T) {
			e := newDEnv(t)
			e.order("o-1", true)
			e.ret("r-1", "o-1", 1000, from)
			mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))
			if got := e.status("r-1"); got != store.ReturnStatusRefundDecided || e.returns.rulings != 1 {
				t.Fatalf("status %v after %d rulings", got, e.returns.rulings)
			}
			if err := order.CheckReturnTransition(from, store.ReturnStatusRefundDecided, order.ActorDispute); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestDisputeCapsTheReturnAtTheOrderValue(t *testing.T) {
	e := newDEnv(t)
	ctx := context.Background()
	if _, err := e.rig.orders.CreateOrder(ctx, store.Order{Items: oneLine(100000), ID: "o-1", BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: 100000, XuAmount: 400000}); err != nil {
		t.Fatal(err)
	}
	e.rig.pay("o-1")
	if _, err := e.rig.orders.UpdateOrderStatusFrom(ctx, "o-1", store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK"); err != nil {
		t.Fatal(err)
	}
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))
	if got := e.status("r-1"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("status = %d, want REFUNDED", got)
	}
	if rows := e.refundRows("r-1"); len(rows) != 1 || rows[0].GetGoodsPaid() != 500000 || rows[0].GetOrderValue() != 500000 || rows[0].GetXu() != 320000 {
		t.Fatalf("refund rows = %+v, want one with goods of 500000 and 400000 xu", rows)
	}
}

// Scenario: Goodwill: A small refund does not stop a ruling
func TestASmallGoodwillRefundDoesNotStopARuling(t *testing.T) {
	e := newDEnv(t)
	ctx := context.Background()
	for _, paid := range []bool{true, false} {
		id := map[bool]string{true: "o-online", false: "o-cash"}[paid]
		o := store.Order{
			ID: id, BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: 392000, XuAmount: 37000, ShippingFee: 32000,
			DiscountAmount: 50000, PlatformDiscountAmount: 50000,
		}
		if !paid {
			o.PaymentMethod = store.CodPaymentMethod
		}
		e.rig.createOrder(o)
		from := store.OrderStatusPending
		if paid {
			e.rig.pay(id)
			from = store.OrderStatusPaid
		}
		_, err := e.rig.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusShipped, []store.OrderStatus{from}, "TRK-"+id)
		require.NoError(t, err)
		if !paid {
			deliver(t, e.rig.orders, id)
			_, err = e.rig.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, "")
			require.NoError(t, err)
		}
		var lines []string
		for _, item := range e.rig.order(id).Items {
			lines = append(lines, item.ID)
		}
		e.claim("r-"+id, id, store.ReturnStatusRejected, 0, lines...)
		_, err = e.returns.RefundGoodwill(ctx, id, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
			store.Goodwill{RefundID: "g-" + id, Goods: 1, Note: "late"}, time.Now())
		value, money := int64(428999), int64(391999)
		if paid {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, store.ErrRefundAboveRest)
			value, money = 429000, 392000
		}

		claim, err := e.returns.GetReturn(ctx, "r-"+id)
		require.NoError(t, err)
		_, err = e.returns.OpenDisputeHold(ctx, store.HoldAsk{ReturnID: claim.ID, OrderID: id, DisputeID: "d-" + id, BuyerID: claim.BuyerID}, time.Now())
		require.NoError(t, err)

		ev := buyerFavour("evt-"+id, "r-"+id, id)
		ev.disputeID = "d-" + id
		mustOK(t, e.handle(ev))

		got, err := e.returns.GetReturn(ctx, "r-"+id)
		require.NoError(t, err)
		require.NotNil(t, got.Undo)
		assert.Equal(t, value, got.Undo.Value)
		assert.Equal(t, money, got.Undo.Money)
		assert.Equal(t, int64(37000), got.Undo.Xu)
		if !paid {
			assert.Equal(t, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, got.Undo.MoneyState)
		}
	}
}

func TestAGoodwillRefundCannotEmptyARulingOnACashOrder(t *testing.T) {
	e := newDEnv(t)
	ctx := context.Background()
	e.rig.createOrder(store.Order{ID: "o-1", BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: orderTotal, PaymentMethod: store.CodPaymentMethod})
	_, err := e.rig.orders.UpdateOrderStatusFrom(ctx, "o-1", store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPending}, "TRK-1")
	require.NoError(t, err)
	deliver(t, e.rig.orders, "o-1")
	_, err = e.rig.orders.UpdateOrderStatusFrom(ctx, "o-1", store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, "")
	require.NoError(t, err)
	e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
	refund := func(id string, goods int64) error {
		_, err := e.returns.RefundGoodwill(ctx, "o-1", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
			store.Goodwill{RefundID: id, Goods: goods, Note: "late"}, time.Now())
		return err
	}

	var left *store.GoodwillLeft
	require.ErrorAs(t, refund("g-all", orderTotal), &left)
	assert.Equal(t, int64(600000), left.Goods)
	require.NoError(t, refund("g-rest", 600000))

	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))

	got, err := e.returns.GetReturn(ctx, "r-1")
	require.NoError(t, err)
	require.NotNil(t, got.Undo)
	assert.Equal(t, int64(400000), got.Undo.Money)
	assert.Equal(t, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, got.Undo.MoneyState)
	_, err = e.returns.ReportCashPaid(ctx, "r-1", store.By{})
	assert.ErrorIs(t, err, store.ErrReturnStatusConflict)
}

func TestTwoRejectedClaimsOfTheSameGoodsAreReservedOnce(t *testing.T) {
	e := newDEnv(t)
	ctx := context.Background()
	e.rig.createOrder(store.Order{ID: "o-1", BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: orderTotal, PaymentMethod: store.CodPaymentMethod})
	_, err := e.rig.orders.UpdateOrderStatusFrom(ctx, "o-1", store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPending}, "TRK-1")
	require.NoError(t, err)
	deliver(t, e.rig.orders, "o-1")
	_, err = e.rig.orders.UpdateOrderStatusFrom(ctx, "o-1", store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, "")
	require.NoError(t, err)
	e.ret("r-1", "o-1", 600000, store.ReturnStatusRejected)
	e.ret("r-2", "o-1", 600000, store.ReturnStatusRejected)
	refund := func(id string, goods int64) error {
		_, err := e.returns.RefundGoodwill(ctx, "o-1", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
			store.Goodwill{RefundID: id, Goods: goods, Note: "late"}, time.Now())
		return err
	}

	var left *store.GoodwillLeft
	require.ErrorAs(t, refund("g-over", orderTotal-600000+1), &left)
	assert.Equal(t, int64(orderTotal-600000), left.Goods)
	require.NoError(t, refund("g-rest", orderTotal-600000))
}

func TestARulingOnACancelledOrderChangesNothing(t *testing.T) {
	e := newDEnv(t)
	for i, st := range []store.ReturnStatus{store.ReturnStatusPending, store.ReturnStatusApproved, store.ReturnStatusRejected} {
		id := fmt.Sprintf("c%d", i)
		e.order("o-"+id, true)
		e.ret("r-"+id, "o-"+id, 1000, st)
		if _, err := e.rig.pool.Exec(t.Context(), `UPDATE orders SET status = $2 WHERE id = $1`, "o-"+id, int32(store.OrderStatusCancelled)); err != nil {
			t.Fatal(err)
		}
		mustOK(t, e.handle(buyerFavour("evt-"+id, "r-"+id, "o-"+id)))
		if !e.processed("evt-" + id) {
			t.Fatalf("event %d is not recorded", i)
		}
		if got := e.status("r-" + id); got != st {
			t.Fatalf("return %d = %v, want %v", i, got, st)
		}
	}
	if e.audit.n() != 0 || e.returns.rulings != 3 || e.rig.count(`SELECT count(*) FROM order_undos`) != 0 {
		t.Fatalf("%d audit events, %d rulings", e.audit.n(), e.returns.rulings)
	}

	e.order("o-live", true)
	e.ret("r-live", "o-live", 1000, store.ReturnStatusRejected)
	mustOK(t, e.handle(buyerFavour("evt-live", "r-live", "o-live")))
	if got := e.status("r-live"); got != store.ReturnStatusRefundDecided {
		t.Fatalf("live return = %v", got)
	}
}

func (e *dEnv) holdRows(returnID string) int {
	e.t.Helper()
	var n int
	require.NoError(e.t, e.rig.pool.QueryRow(context.Background(), `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1`, returnID).Scan(&n))
	return n
}

func TestARulingThatNamesAnotherOrderIsParked(t *testing.T) {
	for name, change := range map[string]func(*dEvt){
		"for the seller": func(d *dEvt) { d.ruling = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR },
		"rejected":       func(d *dEvt) { d.status = engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED },
	} {
		t.Run(name, func(t *testing.T) {
			e := newDEnv(t)
			e.order("o-1", true)
			e.ret("r-1", "o-1", 400000, store.ReturnStatusRejected)
			d := buyerFavour("evt-1", "r-1", "o-other")
			change(&d)

			mustPermanent(t, e.handle(d))
			e.wantNothingMoved("r-1", store.ReturnStatusRejected)
			if n := e.holdRows("r-1"); n != 0 {
				t.Fatalf("holds = %d, want 0", n)
			}
		})
	}
}

func (e *dEnv) lineOrder(id string) (first, second string) {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.rig.orders.CreateOrder(ctx, store.Order{
		ID: id, BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: 230000, ShippingFee: 30000,
		Items: []store.OrderItem{{ListingID: "first", Quantity: 1, UnitPrice: 100000}, {ListingID: "second", Quantity: 1, UnitPrice: 100000}},
	}); err != nil {
		e.t.Fatal(err)
	}
	e.rig.pay(id)
	if _, err := e.rig.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-"+id); err != nil {
		e.t.Fatal(err)
	}
	o := e.rig.order(id)
	return o.Items[0].ID, o.Items[1].ID
}

func (e *dEnv) claim(id, orderID string, st store.ReturnStatus, amount int64, lines ...string) {
	e.t.Helper()
	claim := store.OrderReturn{
		ID: id, OrderID: orderID, BuyerID: "buyer-1", SellerID: "seller-1", Reason: "broken", Status: st, RefundAmount: amount, GoodsAmount: amount,
		Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, ReasonCode: orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND,
	}
	if len(lines) > 0 {
		claim.Kind, claim.RefundAmount = orderv1.ReturnKind_RETURN_KIND_GOODS, 0
	}
	for _, line := range lines {
		quantity := int32(1)
		for _, item := range e.rig.order(orderID).Items {
			if item.ID == line {
				quantity = item.Quantity
			}
		}
		claim.Lines = append(claim.Lines, store.ClaimLine{ItemID: line, Quantity: quantity})
	}
	if _, err := e.returns.CreateReturn(context.Background(), claim); err != nil {
		e.t.Fatal(err)
	}
}

func wantRuled(t *testing.T, e *dEnv, goods, shipping int64) {
	t.Helper()
	mustOK(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))
	rows := e.refundRows("r-1")
	if len(rows) != 1 || rows[0].GetGoodsValue() != goods || rows[0].GetShippingValue() != shipping {
		t.Fatalf("refund rows = %+v, want %d goods and %d shipping", rows, goods, shipping)
	}
}

func wantParked(t *testing.T, e *dEnv) {
	t.Helper()
	mustPermanent(t, e.handle(buyerFavour("evt-1", "r-1", "o-1")))
	if got := e.status("r-1"); got != store.ReturnStatusRejected {
		t.Fatalf("status = %d, want REJECTED", got)
	}
}

func TestARejectedClaimWithoutGoodsGetsWhatAReturnLeft(t *testing.T) {
	e := newDEnv(t)
	first, _ := e.lineOrder("o-1")
	e.claim("r-open", "o-1", store.ReturnStatusPending, 0, first)
	e.claim("r-1", "o-1", store.ReturnStatusRejected, 150000)
	wantRuled(t, e, 100000, 0)
}

func TestARulingGivesTheShippingWhateverTheReason(t *testing.T) {
	e := newDEnv(t)
	first, second := e.lineOrder("o-1")
	e.claim("r-gone", "o-1", store.ReturnStatusApproved, 0, first)
	if _, err := e.returns.RefundReturn(context.Background(), "r-gone", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	e.claim("r-1", "o-1", store.ReturnStatusRejected, 0, first, second)
	wantRuled(t, e, 100000, 30000)
}

func TestARulingDoesNotReturnAUnitTwice(t *testing.T) {
	e := newDEnv(t)
	first, _ := e.lineOrder("o-1")
	e.claim("r-open", "o-1", store.ReturnStatusPending, 0, first)
	e.claim("r-1", "o-1", store.ReturnStatusRejected, 0, first)
	wantParked(t, e)
}

func TestARulingWaitsForAClaimThatHoldsAllGoods(t *testing.T) {
	e := newDEnv(t)
	first, _ := e.lineOrder("o-1")
	e.claim("r-open", "o-1", store.ReturnStatusPending, 200000)
	e.claim("r-1", "o-1", store.ReturnStatusRejected, 0, first)
	wantParked(t, e)
	if n := e.holdRows("r-1"); n != 0 {
		t.Fatalf("holds = %d, want 0", n)
	}
}
