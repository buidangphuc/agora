package fake

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// InMemoryCorrections is the in-memory store.CorrectionStore; its own maps are guarded by the mutex of the ledger.
type InMemoryCorrections struct {
	settlement  *InMemorySettlementLedger
	wallet      *InMemoryWalletRepository
	adjustments []memoryAdjustment
}

type memoryAdjustment struct {
	store.Adjustment
	key   string
	items []store.ReconciliationSubject
}

func NewInMemoryCorrections(settlement *InMemorySettlementLedger, wallet *InMemoryWalletRepository) *InMemoryCorrections {
	return &InMemoryCorrections{settlement: settlement, wallet: wallet}
}

func (c *InMemoryCorrections) lock() (unlock func()) {
	s, l := c.settlement, c.settlement.ledger
	s.mu.Lock()
	l.mu.Lock()
	c.wallet.mu.Lock()
	return func() {
		c.wallet.mu.Unlock()
		l.mu.Unlock()
		s.mu.Unlock()
	}
}

// Lines are the lines of a stored batch.
func (c *InMemoryCorrections) Lines(batchID string) []books.Line {
	defer c.lock()()
	return slices.Clone(c.settlement.ledger.books.batches[batchID].Lines)
}

func (c *InMemoryCorrections) CreateAdjustment(_ context.Context, in store.AdjustmentAsked) (store.AdjustmentResult, error) {
	defer c.lock()()
	if stored, found, err := c.stored(in); found || err != nil {
		return stored, err
	}
	orderID := ""
	if in.CorrectsBatchID != "" {
		b, ok := c.settlement.ledger.books.batches[in.CorrectsBatchID]
		if !ok || b.SellerID != in.SellerID {
			return store.AdjustmentResult{}, store.ErrAdjustmentTarget
		}
		if slices.ContainsFunc(c.adjustments, func(a memoryAdjustment) bool { return a.CorrectsBatchID == b.ID }) {
			return store.AdjustmentResult{}, store.ErrAdjustmentAlreadyMade
		}
		orderID = b.OrderID
	}
	return c.insert(in, orderID)
}

func (c *InMemoryCorrections) stored(in store.AdjustmentAsked) (store.AdjustmentResult, bool, error) {
	at := slices.IndexFunc(c.adjustments, func(a memoryAdjustment) bool { return a.key == in.Key })
	if at < 0 {
		return store.AdjustmentResult{}, false, nil
	}
	a := c.adjustments[at]
	var explained store.ReconciliationSubject
	if b, ok := c.settlement.ledger.books.batches[a.CorrectsBatchID]; ok {
		explained, _ = store.ExplainedBy(b)
	}
	if !store.SameRequest(a.Adjustment, a.items, in, explained) {
		return store.AdjustmentResult{}, false, store.ErrAdjustmentKeyTaken
	}
	return store.AdjustmentResult{Adjustment: a.Adjustment, AlreadyBooked: true, Settled: slices.Clone(a.items)}, true, nil
}

func (c *InMemoryCorrections) insert(in store.AdjustmentAsked, orderID string) (store.AdjustmentResult, error) {
	a := store.Adjustment{
		ID: uuid.NewString(), SellerID: in.SellerID, OrderID: orderID, Amount: in.Amount, Reason: in.Reason,
		CorrectsBatchID: in.CorrectsBatchID, Item: in.Item, CreatedAt: time.Now(),
	}
	batch := books.CorrectionBatch(store.KindOfReason(a.Reason), a.ID, a.SellerID, a.OrderID, a.Amount)
	l := c.settlement.ledger
	if _, err := l.books.write(batch); err != nil {
		return store.AdjustmentResult{}, err
	}
	c.adjustments = append(c.adjustments, memoryAdjustment{Adjustment: a, key: in.Key})
	if err := l.money.afterEntries(store.Entered{SellerID: a.SellerID, Batches: []books.Batch{batch}, Reason: a.Reason}); err != nil {
		return store.AdjustmentResult{}, err
	}
	return store.AdjustmentResult{Adjustment: a}, nil
}

func (c *InMemoryCorrections) ListAdjustments(_ context.Context, sellerID string, after store.ListPosition, limit int) ([]store.Adjustment, int64, error) {
	defer c.lock()()
	var all []store.Adjustment
	for _, a := range c.adjustments {
		if sellerID == "" || a.SellerID == sellerID {
			all = append(all, a.Adjustment)
		}
	}
	newestFirst := func(a, b store.Adjustment) int {
		if d := b.CreatedAt.Compare(a.CreatedAt); d != 0 {
			return d
		}
		return strings.Compare(b.ID, a.ID)
	}
	slices.SortFunc(all, newestFirst)
	total := int64(len(all))
	if !after.At.IsZero() {
		all = slices.DeleteFunc(all, func(a store.Adjustment) bool {
			return newestFirst(a, store.Adjustment{ID: after.ID, CreatedAt: after.At}) <= 0
		})
	}
	return all[:min(limit, len(all))], total, nil
}

var _ store.CorrectionStore = (*InMemoryCorrections)(nil)

// Item is a difference of the nightly comparison, which the in-memory store does not run.
type Item struct {
	Rule, ID, Ours, Theirs string
	FirstSeen, LastSeen    time.Time
	Resolved               bool
	Amount                 *Amount
}

type Amount struct {
	Ours, Theirs, SellerID, OrderID string
	Amount                          int64
	ComparedAt                      time.Time
}

func (c *InMemoryCorrections) PutItem(Item)                                          {}
func (c *InMemoryCorrections) PutCashSale(orderID, sellerID string)                  {}
func (c *InMemoryCorrections) PutUndo(orderID, undoID, sellerID string, booked bool) {}

func (c *InMemoryCorrections) TargetExists(context.Context, store.AdjustmentAsked) (bool, error) {
	return false, nil
}
