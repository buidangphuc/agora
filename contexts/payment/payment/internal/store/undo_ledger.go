package store

import (
	"slices"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func ended(rows []UndoRow, current string) bool {
	return slices.ContainsFunc(rows, func(r UndoRow) bool { return r.Booked() && r.Undo.ID != current && r.Undo.EndsOrder() })
}

// bookBatches writes what one booked undo of a credited order moves; commission is that of the sale, 0 for cash.
func bookBatches(tx UndoTx, commission int64, rows []UndoRow, u books.Undo, cashDone bool) error {
	over := ended(rows, u.ID)
	batch, ok := u.Batch(commission)
	if ok {
		if _, err := tx.Write(batch); err != nil {
			return err
		}
	}
	agora := u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA
	if agora && (u.Kind != orderv1.UndoKind_UNDO_KIND_GOODWILL || !over) {
		var cost int64
		for _, l := range batch.Lines {
			if l.Account == books.Seller {
				cost = -l.Amount
			}
		}
		if c, ok := u.Compensation(cost); ok && u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_NONE {
			if _, err := tx.Write(c); err != nil {
				return err
			}
		}
		if cashDone {
			if err := payCash(tx, u); err != nil {
				return err
			}
		}
	}
	if !u.EndsOrder() || over {
		return nil
	}
	return takeBack(tx, rows, u)
}

func payCash(tx UndoTx, u books.Undo) error {
	if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		return nil
	}
	if c, ok := u.CompensationCash(); ok {
		if _, err := tx.Write(c); err != nil {
			return err
		}
	}
	return nil
}

// takeBack takes the compensations of goodwill refunds back once the seller owes the whole order.
func takeBack(tx UndoTx, rows []UndoRow, u books.Undo) error {
	batches, err := tx.OrderBatches(u.OrderID)
	if err != nil {
		return err
	}
	goodwill := map[string]bool{}
	for _, r := range rows {
		goodwill[r.Undo.ID] = r.Booked() && r.Undo.Kind == orderv1.UndoKind_UNDO_KIND_GOODWILL
	}
	var paid int64
	for _, b := range batches {
		for _, l := range b.Lines {
			if l.Account == books.Compensation && goodwill[b.ReferenceID] {
				paid -= l.Amount
			}
		}
	}
	if paid <= 0 {
		return nil
	}
	if back, ok := u.CompensationBack(paid); ok {
		if _, err := tx.Write(back); err != nil {
			return err
		}
	}
	return nil
}

func sellerNet(batches []books.Batch, undoID string) int64 {
	var net int64
	for _, b := range batches {
		if b.ReferenceID != undoID {
			continue
		}
		for _, l := range b.Lines {
			if l.Account == books.Seller {
				net += l.Amount
			}
		}
	}
	return net
}
