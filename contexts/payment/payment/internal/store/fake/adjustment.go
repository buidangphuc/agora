package fake

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// InMemoryCorrections is the in-memory store.CorrectionStore; its own maps are guarded by the mutex of the ledger.
type InMemoryCorrections struct {
	settlement  *InMemorySettlementLedger
	wallet      *InMemoryWalletRepository
	adjustments []memoryAdjustment
	items       map[store.ReconciliationSubject]Item
}

type memoryAdjustment struct {
	store.Adjustment
	key   string
	items []store.ReconciliationSubject
	texts []Item
}

func NewInMemoryCorrections(settlement *InMemorySettlementLedger, wallet *InMemoryWalletRepository) *InMemoryCorrections {
	return &InMemoryCorrections{settlement: settlement, wallet: wallet, items: map[store.ReconciliationSubject]Item{}}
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

func (c *InMemoryCorrections) CreateAdjustment(_ context.Context, in store.AdjustmentAsked) (out store.AdjustmentResult, err error) {
	defer c.lock()()
	if stored, found, err := c.stored(in); found || err != nil {
		return stored, err
	}
	restore := c.settlement.ledger.money.save()
	defer func() {
		if err != nil {
			restore()
		}
	}()
	return c.book(in)
}

func (c *InMemoryCorrections) book(in store.AdjustmentAsked) (store.AdjustmentResult, error) {
	var none store.AdjustmentResult
	money := c.settlement.ledger.money
	erased := money.erased[in.SellerID]
	var target memoryTarget
	var err error
	switch in.Reason {
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING:
		if erased && in.Amount > 0 {
			return none, store.ErrAdjustmentSellerErased
		}
		if target, err = c.targetOf(in); err != nil {
			return none, err
		}
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF:
		for _, p := range c.wallet.payouts {
			if p.SellerID == in.SellerID && (p.Status == store.PayoutStatusPending || p.Status == store.PayoutStatusProcessing) {
				return none, store.ErrAdjustmentPayoutOpen
			}
		}
	}
	balance := money.balanceOf(in.SellerID)
	if balance != in.ExpectedBalance {
		return none, refused(store.ErrAdjustmentBalanceChanged, "balance", balance)
	}
	if in.Reason != paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING {
		money.openDebtRow(in.SellerID)
		switch {
		case in.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF && !store.WithinDebt(balance, in.Amount):
			return none, refused(store.ErrAdjustmentAboveDebt, "debt", max(-balance, 0))
		case in.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID && erased && !store.WithinDebt(balance, in.Amount):
			return none, store.ErrAdjustmentSellerErased
		}
	}
	return c.insert(in, target)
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

func (c *InMemoryCorrections) insert(in store.AdjustmentAsked, target memoryTarget) (store.AdjustmentResult, error) {
	a := store.Adjustment{
		ID: uuid.NewString(), SellerID: in.SellerID, OrderID: target.orderID, Amount: in.Amount, Reason: in.Reason,
		CorrectsBatchID: in.CorrectsBatchID, Item: in.Item, CreatedAt: time.Now(),
	}
	batch := books.CorrectionBatch(store.KindOfReason(a.Reason), a.ID, a.SellerID, a.OrderID, a.Amount)
	l := c.settlement.ledger
	if _, err := l.books.write(batch); err != nil {
		return store.AdjustmentResult{}, err
	}
	var subjects []store.ReconciliationSubject
	for _, it := range target.settles {
		subjects = append(subjects, subjectOf(it))
	}
	c.adjustments = append(c.adjustments, memoryAdjustment{
		Adjustment: a, key: in.Key, items: store.SortSubjects(subjects), texts: target.settles,
	})
	if err := l.money.afterEntries(store.Entered{SellerID: a.SellerID, Batches: []books.Batch{batch}, Reason: a.Reason}); err != nil {
		return store.AdjustmentResult{}, err
	}
	return store.AdjustmentResult{Adjustment: a, Settled: slices.Clone(subjects)}, nil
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

// PutItem stores or replaces a difference.
func (c *InMemoryCorrections) PutItem(it Item) {
	defer c.lock()()
	c.items[store.ReconciliationSubject{Rule: it.Rule, ID: it.ID}] = it
}

func (c *InMemoryCorrections) PutCashSale(orderID, sellerID string) {
	defer c.lock()()
	c.settlement.cashSales[orderID] = store.CodSale{OrderID: orderID, SellerID: sellerID}
}

func (c *InMemoryCorrections) PutUndo(orderID, undoID, sellerID string, booked bool) {
	defer c.lock()()
	r := store.UndoRow{State: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED}
	r.Undo.ID, r.Undo.OrderID, r.Undo.SellerID = undoID, orderID, sellerID
	if booked {
		r.State = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
	}
	c.settlement.undos[undoID] = r
}

// PutPayoutStatus stores a status that no call of the store reaches.
func (c *InMemoryCorrections) PutPayoutStatus(id string, status store.PayoutStatus) {
	defer c.lock()()
	p := c.wallet.payouts[id]
	p.Status = status
	c.wallet.payouts[id] = p
}

// PutPayoutAmount stores an amount that the batch of the payout does not have.
func (c *InMemoryCorrections) PutPayoutAmount(id string, amount int64) {
	defer c.lock()()
	p := c.wallet.payouts[id]
	p.Amount = amount
	c.wallet.payouts[id] = p
}

func (c *InMemoryCorrections) TargetExists(_ context.Context, in store.AdjustmentAsked) (bool, error) {
	defer c.lock()()
	if store.IsDebtReason(in.Reason) {
		return slices.ContainsFunc(c.settlement.ledger.books.ofSeller(in.SellerID), func(b books.Batch) bool {
			return slices.ContainsFunc(b.Lines, func(l books.Line) bool { return l.Account == books.Seller })
		}), nil
	}
	if in.CorrectsBatchID != "" {
		_, found := c.settlement.ledger.books.batches[in.CorrectsBatchID]
		return found, nil
	}
	_, found := c.items[in.Item]
	return found, nil
}
