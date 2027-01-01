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
	released map[string]release
	debts    map[string]store.CashDebt
}

type release struct {
	SellerID string
	At       time.Time
}

func newMemoryBooks() *memoryBooks {
	return &memoryBooks{batches: map[string]books.Batch{}, released: map[string]release{}, at: map[string]time.Time{}, debts: map[string]store.CashDebt{}}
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
func (r *InMemoryLedgerRepository) Release(orderID, sellerID string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.books.released[orderID]; !ok {
		r.books.released[orderID] = release{SellerID: sellerID, At: at}
	}
}

func (r *InMemoryLedgerRepository) releaseAndTell(orderID, sellerID string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.books.released[orderID]; ok {
		return
	}
	r.books.released[orderID] = release{SellerID: sellerID, At: at}
	var amount int64
	for _, b := range r.books.ofOrder(orderID) {
		if b.SellerID == sellerID {
			amount += store.SellerAmount(b)
		}
	}
	if amount > 0 {
		r.money.tellBalance(store.ReleaseOf(orderID, sellerID, amount, at))
	}
}

// BookReleased books a sale of amount of an order whose returns are closed. Test seeding only.
func (r *InMemoryLedgerRepository) BookReleased(sellerID string, amount int64) error {
	orderID := uuid.NewString()
	sale, _ := books.Sale{OrderID: orderID, SellerID: sellerID, Money: amount}.Batch()
	if _, err := r.Book(sale); err != nil {
		return err
	}
	r.Release(orderID, sellerID, time.Now())
	return nil
}
