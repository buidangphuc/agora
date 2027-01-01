package fake

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// memoryBooks is guarded by the mutex of InMemoryLedgerRepository.
type memoryBooks struct {
	batches  map[string]books.Batch
	order    []string
	at       map[string]time.Time
	released map[string]bool
	debts    map[string]store.CashDebt
}

func newMemoryBooks() *memoryBooks {
	return &memoryBooks{batches: map[string]books.Batch{}, released: map[string]bool{}, at: map[string]time.Time{}, debts: map[string]store.CashDebt{}}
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
	m.at[b.ID] = time.Now()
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

// Book writes b into the in-memory books, with the rules of books.Write.
func (r *InMemoryLedgerRepository) Book(b books.Batch) (created bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.books.write(b)
}

// Release ends the hold of an order.
func (r *InMemoryLedgerRepository) Release(orderID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.books.released[orderID] = true
}

// BookReleased books a sale of amount of an order whose returns are closed. Test seeding only.
func (r *InMemoryLedgerRepository) BookReleased(sellerID string, amount int64) error {
	orderID := uuid.NewString()
	sale, _ := books.Sale{OrderID: orderID, SellerID: sellerID, Money: amount}.Batch()
	if _, err := r.Book(sale); err != nil {
		return err
	}
	r.Release(orderID)
	return nil
}
