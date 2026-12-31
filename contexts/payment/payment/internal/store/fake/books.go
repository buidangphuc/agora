package fake

import (
	"fmt"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

// memoryBooks is guarded by the mutex of InMemoryLedgerRepository.
type memoryBooks struct {
	batches  map[string]books.Batch
	order    []string
	released map[string]bool
}

func newMemoryBooks() *memoryBooks {
	return &memoryBooks{batches: map[string]books.Batch{}, released: map[string]bool{}}
}

func (m *memoryBooks) write(b books.Batch) (created bool, err error) {
	if len(b.Lines) == 0 {
		return false, nil
	}
	if err := b.Check(); err != nil {
		return false, err
	}
	if stored, ok := m.batches[b.ID]; ok {
		if !stored.SameContent(b) {
			return false, fmt.Errorf("%w: %s", books.ErrBatchConflict, b.ID)
		}
		return false, nil
	}
	m.batches[b.ID] = b
	m.order = append(m.order, b.ID)
	return true, nil
}

func (m *memoryBooks) ofSeller(sellerID string) []books.Batch {
	return m.where(func(b books.Batch) bool { return b.SellerID == sellerID })
}

func (m *memoryBooks) ofOrder(orderID string) []books.Batch {
	return m.where(func(b books.Batch) bool { return b.OrderID == orderID })
}

func (m *memoryBooks) where(keep func(books.Batch) bool) []books.Batch {
	var out []books.Batch
	for _, id := range m.order {
		if b := m.batches[id]; keep(b) {
			out = append(out, b)
		}
	}
	return out
}
