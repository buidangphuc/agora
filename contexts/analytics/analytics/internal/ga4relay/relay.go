package ga4relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	orderPaidType = "platform.order.v1.OrderPaidEvent"
	maxItems      = 200
	retryBudget   = 25 * time.Second
	stuckClaimAge = 5 * time.Minute
	releaseBound  = 5 * time.Second
)

// Sender delivers a Measurement Protocol body.
type Sender interface {
	Send(ctx context.Context, body []byte) error
}

// ErrDeadLetter marks a record that can never be relayed.
var ErrDeadLetter = errors.New("ga4relay: dead letter")

// RelayConfig wires a Relay.
type RelayConfig struct {
	Mappings MappingStore
	Ledger   Ledger
	Sender   Sender
	Now      func() time.Time
	Logger   *slog.Logger
	KeyFP    *kafkax.Fingerprinter
	Purgers  []Purger
}

// ConsumerOptions returns the SDK consumer options for the relay: one record
// per poll keeps a GA4 outage under the rebalance timeout.
func ConsumerOptions(s config.Settings) consume.Options {
	return consume.Options{DLQTopic: s.GA4.RelayDLQTopic, MaxPollRecords: 1, RetryBudget: retryBudget}
}

// Relay turns OrderPaidEvents into GA4 purchase events.
type Relay struct {
	cfg RelayConfig

	mu       sync.Mutex
	failed   map[FailReason]int64
	skipped  map[SkipReason]int64
	paidMiss int64
	stuck    int64
	locks    map[string]*orderLock
}

type orderLock struct {
	mu   sync.Mutex
	refs int
}

// NewRelay builds a Relay.
func NewRelay(cfg RelayConfig) *Relay {
	return &Relay{cfg: cfg, failed: map[FailReason]int64{}, skipped: map[SkipReason]int64{}, locks: map[string]*orderLock{}}
}

func (r *Relay) incFailed(reason FailReason)  { r.mu.Lock(); r.failed[reason]++; r.mu.Unlock() }
func (r *Relay) incSkipped(reason SkipReason) { r.mu.Lock(); r.skipped[reason]++; r.mu.Unlock() }

// FailedCount returns the failed-event count for reason.
func (r *Relay) FailedCount(reason FailReason) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed[reason]
}

// SkippedCount returns the skipped-event count for reason.
func (r *Relay) SkippedCount(reason SkipReason) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.skipped[reason]
}

// PaidAtMissingCount returns how many paid events had no paid_at.
func (r *Relay) PaidAtMissingCount() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.paidMiss
}

// StuckClaims returns the gauge ga4_relay_stuck_claims set by the last PurgeTick.
func (r *Relay) StuckClaims() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stuck
}

// PurgeTick purges expired rows, then sets the stuck-claim gauge and warns with
// the count when a claim has had no outcome for over five minutes.
func (r *Relay) PurgeTick(ctx context.Context) error {
	for _, p := range r.cfg.Purgers {
		n, err := p.Purge(ctx)
		if err != nil {
			return fmt.Errorf("ga4 relay retention purge: %w", err)
		}
		r.logger().InfoContext(ctx, "ga4 relay retention purge", "deleted", n)
	}
	n, err := r.cfg.Ledger.StuckClaims(ctx, stuckClaimAge)
	if err != nil {
		return fmt.Errorf("ga4 relay stuck claims: %w", err)
	}
	r.mu.Lock()
	r.stuck = n
	r.mu.Unlock()
	if n > 0 {
		r.logger().WarnContext(ctx, "ga4 relay stuck claims", "count", n)
	}
	return nil
}

func (r *Relay) release(ctx context.Context, orderID string) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseBound)
	defer cancel()
	if err := r.cfg.Ledger.Release(rctx, orderID); err != nil {
		r.logger().WarnContext(rctx, "ga4 relay claim release failed", "err", err)
	}
}

func (r *Relay) lock(orderID string) func() {
	r.mu.Lock()
	l := r.locks[orderID]
	if l == nil {
		l = &orderLock{}
		r.locks[orderID] = l
	}
	l.refs++
	r.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		r.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(r.locks, orderID)
		}
		r.mu.Unlock()
	}
}

func (r *Relay) logger() *slog.Logger {
	if r.cfg.Logger != nil {
		return r.cfg.Logger
	}
	return slog.Default()
}

func (r *Relay) deadLetter(rec consume.Record, reason FailReason, cause error) error {
	r.incFailed(reason)
	args := []any{"topic", rec.Topic, "reason", reason}
	if r.cfg.KeyFP != nil {
		args = append(args, "key_fp", r.cfg.KeyFP.Of(rec.Key))
	}
	r.logger().Warn("ga4 relay dead-lettered record", args...)
	if cause != nil {
		return consume.Permanent(fmt.Errorf("%w: %s: %w", ErrDeadLetter, reason, cause))
	}
	return consume.Permanent(fmt.Errorf("%w: %s", ErrDeadLetter, reason))
}

// Handle processes one record. nil means sent, skipped, ignored or already sent.
func (r *Relay) Handle(ctx context.Context, rec consume.Record) error {
	err := r.handle(ctx, rec)
	if err != nil && !errors.Is(err, ErrDeadLetter) {
		r.incFailed(FailStore)
	}
	return err
}

func (r *Relay) handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return r.deadLetter(rec, FailInvalid, nil)
	}
	if env.GetType() != orderPaidType {
		return nil
	}
	var ev orderv1.OrderPaidEvent
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil || ev.GetOrderId() == "" {
		return r.deadLetter(rec, FailInvalid, nil)
	}
	orderID := ev.GetOrderId()

	unlock := r.lock(orderID)
	defer unlock()

	sent, err := r.cfg.Ledger.Sent(ctx, orderID)
	if err != nil {
		return err
	}
	if sent {
		return nil
	}
	clientID, ok, err := r.cfg.Mappings.Get(ctx, ev.GetBuyerId())
	if err != nil {
		return err
	}
	if !ok || clientID == "" {
		r.incSkipped(SkipNoClientID)
		return nil
	}
	claimed, err := r.cfg.Ledger.Claim(ctx, orderID)
	if err != nil {
		return err
	}
	if !claimed {
		r.incSkipped(SkipClaimed)
		return nil
	}
	if ev.GetPaidAt() == nil {
		r.mu.Lock()
		r.paidMiss++
		r.mu.Unlock()
	}
	body, err := buildPayload(clientID, &ev)
	if err != nil {
		r.release(ctx, orderID)
		return err
	}
	if err := r.cfg.Sender.Send(ctx, body); err != nil {
		var se *SendError
		if errors.As(err, &se) {
			r.release(ctx, orderID)
			return r.deadLetter(rec, se.Reason, err)
		}
		return err
	}
	return r.cfg.Ledger.MarkSent(ctx, orderID)
}

type gaItem struct {
	ItemID   string `json:"item_id"`
	Quantity int32  `json:"quantity"`
	Price    int64  `json:"price"`
	Currency string `json:"currency"`
}

type gaParams struct {
	TransactionID string   `json:"transaction_id"`
	Currency      string   `json:"currency"`
	Value         int64    `json:"value"`
	Items         []gaItem `json:"items"`
}

type gaEvent struct {
	Name   string   `json:"name"`
	Params gaParams `json:"params"`
}

type gaPayload struct {
	ClientID        string    `json:"client_id"`
	TimestampMicros *int64    `json:"timestamp_micros,omitempty"`
	Events          []gaEvent `json:"events"`
}

func buildPayload(clientID string, ev *orderv1.OrderPaidEvent) ([]byte, error) {
	items := make([]gaItem, 0, len(ev.GetItems()))
	for _, it := range ev.GetItems() {
		if len(items) == maxItems {
			break
		}
		id := it.GetListingId()
		if v := it.GetVariantId(); v != "" {
			id += ":" + v
		}
		cur := it.GetCurrency()
		if cur == "" {
			cur = ev.GetCurrency()
		}
		items = append(items, gaItem{ItemID: id, Quantity: it.GetQuantity(), Price: it.GetUnitPrice(), Currency: cur})
	}
	p := gaPayload{
		ClientID: clientID,
		Events: []gaEvent{{Name: warehouse.GA4EventName(warehouse.EventPurchase), Params: gaParams{
			TransactionID: ev.GetOrderId(), Currency: ev.GetCurrency(), Value: ev.GetTotalAmount(), Items: items,
		}}},
	}
	if ev.GetPaidAt() != nil {
		us := ev.GetPaidAt().AsTime().UnixMicro()
		p.TimestampMicros = &us
	}
	return json.Marshal(p)
}
