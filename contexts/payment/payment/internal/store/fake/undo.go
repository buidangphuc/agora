package fake

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type fakeTransfer struct {
	txnID  string
	amount int64
}

// memoryUndoTx runs under the settling mutex and the mutexes of the settlement ledger and of the ledger; a failed run restores what it changed.
type memoryUndoTx struct {
	s    *InMemorySettlementLedger
	took *[]books.Batch
}

func (s *InMemorySettlementLedger) inUndoTx(run func(store.UndoTx) error) error {
	s.payments.settling.Lock()
	defer s.payments.settling.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger.mu.Lock()
	defer s.ledger.mu.Unlock()

	s.payments.mu.RLock()
	payments := maps.Clone(s.payments.data)
	s.payments.mu.RUnlock()
	m := s.ledger.books
	batches, order, at := maps.Clone(m.batches), slices.Clone(m.order), maps.Clone(m.at)
	debts := maps.Clone(m.debts)
	undos, cash, transfers, answers := maps.Clone(s.undos), maps.Clone(s.cashSales), maps.Clone(s.transfers), len(s.answers)
	undoIDs, createdAt := len(s.undoIDs), maps.Clone(s.createdAt)

	restore := s.ledger.money.save()

	var took []books.Batch
	err := run(memoryUndoTx{s: s, took: &took})
	if err == nil {
		var entered store.Entered
		var wrote bool
		if entered, wrote, err = store.EnteredOf(took); wrote {
			err = s.ledger.money.afterEntries(entered)
		}
	}
	if err != nil {
		restore()
		s.payments.mu.Lock()
		s.payments.data = payments
		s.payments.mu.Unlock()
		m.batches, m.order, m.at, m.debts = batches, order, at, debts
		s.undos, s.cashSales, s.transfers, s.answers = undos, cash, transfers, s.answers[:answers]
		s.undoIDs, s.createdAt = s.undoIDs[:undoIDs], createdAt
	}
	return err
}

func (s *InMemorySettlementLedger) BookUndo(_ context.Context, in store.UndoAsked) (store.UndoAnswer, error) {
	var out store.UndoAnswer
	err := s.inUndoTx(func(tx store.UndoTx) error {
		var err error
		out, err = store.BookUndoIn(tx, in, time.Now().UTC())
		return err
	})
	if err != nil {
		return store.UndoAnswer{}, err
	}
	return out, nil
}

func (s *InMemorySettlementLedger) MoveUndoCash(_ context.Context, undoID string, state orderv1.UndoMoneyState) error {
	return s.inUndoTx(func(tx store.UndoTx) error { return store.MoveCashIn(tx, undoID, state, time.Now().UTC()) })
}

func (s *InMemorySettlementLedger) CreditSettlement(_ context.Context, orderID, sellerID string, c store.Commissionable) (store.CreditResult, error) {
	var out store.CreditResult
	if sellerID == "" {
		return out, errSellerRequired
	}
	err := s.inUndoTx(func(tx store.UndoTx) error {
		var err error
		out, err = store.CreditSaleIn(tx, orderID, sellerID, c, time.Now().UTC())
		return err
	})
	if err != nil {
		return store.CreditResult{}, err
	}
	return out, nil
}

func (s *InMemorySettlementLedger) CreditCodShare(_ context.Context, sale store.CodSale) error {
	return s.inUndoTx(func(tx store.UndoTx) error { return store.CreditCashIn(tx, sale, time.Now().UTC()) })
}

// Answers returns the answers sent so far.
func (s *InMemorySettlementLedger) Answers() []store.UndoAnswer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.answers)
}

func (s *InMemorySettlementLedger) lateArrived(orderID string, u store.Unmatched) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.undos["cancel:"+orderID]; ok {
		s.saveAndAnswerLocked(r.WithLateMoney(u, time.Now().UTC()))
	}
}

func (s *InMemorySettlementLedger) transferMoved(id string, status store.ProviderRefundStatus, byHand bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.undos {
		if r.TransferID == id {
			s.saveAndAnswerLocked(r.WithTransfer(status, byHand, time.Now().UTC()))
		}
	}
}

func (s *InMemorySettlementLedger) saveAndAnswerLocked(r store.UndoRow, changed bool) {
	if changed {
		s.undos[r.Undo.ID] = r
		s.answers = append(s.answers, r.Answer())
	}
}

func (s *InMemorySettlementLedger) cancelledUnpaid(orderID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.undos["cancel:"+orderID]
	return ok && r.Booked() && r.Undo.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE
}

func (t memoryUndoTx) LockOrder(string) error  { return nil }
func (t memoryUndoTx) LockSeller(string) error { return nil }

func (t memoryUndoTx) paymentsOf(orderID string) []store.PaymentTransaction {
	out := t.s.payments.OrderTransactions(orderID)
	slices.SortFunc(out, func(a, b store.PaymentTransaction) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

func (t memoryUndoTx) LockSettledPayment(orderID string) (store.PaymentTransaction, bool, error) {
	for _, p := range t.paymentsOf(orderID) {
		if store.IsSettled(p.Status) {
			return p, true, nil
		}
	}
	return store.PaymentTransaction{}, false, nil
}

func (t memoryUndoTx) LockLatestPayment(orderID string) (store.PaymentTransaction, bool, error) {
	all := t.paymentsOf(orderID)
	if len(all) == 0 {
		return store.PaymentTransaction{}, false, nil
	}
	for _, p := range all {
		if p.Status != store.PaymentStatusCancelled {
			return p, true, nil
		}
	}
	return all[0], true, nil
}

func (t memoryUndoTx) SavePayment(p store.PaymentTransaction) error {
	p.UpdatedAt = time.Now()
	t.s.payments.mu.Lock()
	defer t.s.payments.mu.Unlock()
	t.s.payments.data[p.ID] = p
	return nil
}

func (t memoryUndoTx) LateMoney(paymentID string) (store.LateTransfer, bool, error) {
	late, ok := t.s.payments.lateOf(paymentID)
	return late.LateTransfer, ok, nil
}

func (t memoryUndoTx) RequestTransfer(p store.PaymentTransaction, id string, amount int64) error {
	sum := amount
	for _, x := range t.s.transfers {
		if x.txnID == p.SettledTxnID {
			sum += x.amount
		}
	}
	if received, known := t.s.payments.received(p.SettledTxnID); known && sum > received {
		return store.ErrRefundAboveReceipt
	}
	t.s.transfers[id] = fakeTransfer{txnID: p.SettledTxnID, amount: amount}
	return nil
}

func (t memoryUndoTx) UndoRow(undoID string) (store.UndoRow, bool, error) {
	r, ok := t.s.undos[undoID]
	return r, ok, nil
}

func (t memoryUndoTx) LockUndoRow(undoID string) (store.UndoRow, bool, error) {
	return t.UndoRow(undoID)
}

func (t memoryUndoTx) OrderUndos(orderID string) ([]store.UndoRow, error) {
	var out []store.UndoRow
	for _, r := range t.s.undos {
		if r.Undo.OrderID == orderID {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b store.UndoRow) int {
		return cmp.Or(cmp.Compare(a.Undo.Seq, b.Undo.Seq), cmp.Compare(a.Undo.ID, b.Undo.ID))
	})
	return out, nil
}

func (t memoryUndoTx) SaveUndo(r store.UndoRow) error {
	stored, ok := t.s.undos[r.Undo.ID]
	if ok && stored.Undo.OrderID != r.Undo.OrderID {
		return fmt.Errorf("%w: %s belongs to another order", store.ErrUndoDiffers, r.Undo.ID)
	}
	if !ok {
		t.s.undoIDs = append(t.s.undoIDs, r.Undo.ID)
		t.s.createdAt[r.Undo.ID] = time.Now()
	}
	t.s.undos[r.Undo.ID] = r
	return nil
}

func (t memoryUndoTx) Sale(orderID string) (store.SaleRecord, bool, error) {
	b, ok := t.s.ledger.books.batches["sale:"+orderID]
	if !ok {
		return store.SaleRecord{}, false, nil
	}
	out := store.SaleRecord{SellerID: b.SellerID}
	for _, l := range b.Lines {
		if l.Account == books.Commission {
			out.Commission = l.Amount
		}
	}
	return out, true, nil
}

func (t memoryUndoTx) CashSale(orderID string) (bool, error) {
	_, ok := t.s.cashSales[orderID]
	return ok, nil
}

func (t memoryUndoTx) InsertCashSale(sale store.CodSale) (bool, error) {
	if _, ok := t.s.cashSales[sale.OrderID]; ok {
		return false, nil
	}
	t.s.cashSales[sale.OrderID] = sale
	return true, nil
}

func (t memoryUndoTx) Write(b books.Batch) (bool, error) {
	created, err := t.s.ledger.books.write(b)
	if err == nil && created && store.HasSellerLine(b) {
		*t.took = append(*t.took, b)
	}
	return created, err
}

func (t memoryUndoTx) OrderBatches(orderID string) ([]books.Batch, error) {
	return t.s.ledger.books.ofOrder(orderID), nil
}

func (t memoryUndoTx) Answer(a store.UndoAnswer) error {
	if a.State == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_UNSPECIFIED {
		return errAnswerWithoutState
	}
	t.s.answers = append(t.s.answers, a)
	return nil
}

var (
	errSellerRequired     = errors.New("seller id is required")
	errAnswerWithoutState = errors.New("an answer without a booking state")
)
