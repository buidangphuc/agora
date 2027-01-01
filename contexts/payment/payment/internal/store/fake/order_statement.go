package fake

import (
	"cmp"
	"context"
	"slices"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *InMemorySettlementLedger) OrderStatement(_ context.Context, orderID string, reader store.StatementReader) (store.OrderStatement, error) {
	return store.StatementFor(s.statementRecord(orderID), reader)
}

func (s *InMemorySettlementLedger) statementRecord(orderID string) store.StatementRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger.mu.RLock()
	defer s.ledger.mu.RUnlock()

	r := store.StatementRecord{OrderID: orderID}
	if orderID == "" {
		return r
	}
	m := s.ledger.books
	for _, b := range m.ofOrder(orderID) {
		r.Batches = append(r.Batches, store.BookedBatch{Batch: b, At: m.at[b.ID]})
	}
	slices.SortFunc(r.Batches, func(a, b store.BookedBatch) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	if sale, ok := s.cashSales[orderID]; ok {
		r.CashSale = &sale
	}
	if released, ok := m.released[orderID]; ok {
		r.ReleasedTo, r.ReleasedAt = released.SellerID, &released.At
	}
	var rows []store.UndoRow
	for _, row := range s.undos {
		if row.Undo.OrderID == orderID && row.Undo.SellerID != "" {
			rows = append(rows, row)
		}
	}
	slices.SortFunc(rows, func(a, b store.UndoRow) int {
		return cmp.Or(cmp.Compare(a.Undo.Seq, b.Undo.Seq), cmp.Compare(a.Undo.ID, b.Undo.ID))
	})
	for _, row := range rows {
		u := store.StatementUndo{SellerID: row.Undo.SellerID}
		if row.Booked() && row.CashState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE {
			u.GivenBack = row.Undo.Money
		}
		r.Undos = append(r.Undos, u)
	}
	return r
}
