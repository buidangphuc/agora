package fake

import (
	"maps"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// memoryMoney is guarded by the mutex of InMemoryLedgerRepository.
type memoryMoney struct {
	books    *memoryBooks
	debts    []store.SellerDebt
	erased   map[string]bool
	payouts  []store.PayoutRequest
	balances []store.BalanceChange
	loose    []store.UnmatchedChange
}

func newMemoryMoney(books *memoryBooks) *memoryMoney {
	return &memoryMoney{books: books, erased: map[string]bool{}}
}

func (m *memoryMoney) save() (restore func()) {
	saved := *m
	saved.debts, saved.erased = slices.Clone(m.debts), maps.Clone(m.erased)
	saved.payouts, saved.balances, saved.loose = slices.Clone(m.payouts), slices.Clone(m.balances), slices.Clone(m.loose)
	return func() { *m = saved }
}

func (m *memoryMoney) balanceOf(sellerID string) int64 {
	var balance int64
	for _, b := range m.books.ofSeller(sellerID) {
		balance += store.SellerAmount(b)
	}
	return balance
}

func (m *memoryMoney) openAt(sellerID string) int {
	return slices.IndexFunc(m.debts, func(d store.SellerDebt) bool { return d.SellerID == sellerID && d.ClosedAt == nil })
}

func (m *memoryMoney) settleDebt(balance int64, e store.Entered, now time.Time) (*store.SellerDebt, *store.BalanceChange) {
	at := m.openAt(e.SellerID)
	var open *store.SellerDebt
	var cause books.Batch
	if at >= 0 {
		open = &m.debts[at]
	} else if balance < 0 {
		var ok bool
		if cause, ok = e.TookFrom(); !ok {
			cause, _ = (store.Entered{Batches: m.books.ofSeller(e.SellerID)}).TookFrom()
		}
	}
	row, change := store.NextDebt(open, balance, e, cause, now)
	switch {
	case row == nil:
	case at < 0:
		m.debts = append(m.debts, *row)
	default:
		m.debts[at] = *row
	}
	return row, change
}

func (m *memoryMoney) afterEntries(e store.Entered) error {
	now := time.Now()
	if _, change := m.settleDebt(m.balanceOf(e.SellerID), e, now); change != nil {
		m.tellBalance(*change)
	}
	for _, b := range e.Batches {
		if !store.CreditsSale(b, e.SellerID) || m.books.released[b.OrderID].SellerID != e.SellerID {
			continue
		}
		var amount int64
		for _, x := range m.books.ofOrder(b.OrderID) {
			if x.SellerID == e.SellerID {
				amount += store.SellerAmount(x)
			}
		}
		if amount > 0 {
			m.tellBalance(store.ReleaseOf(b.OrderID, e.SellerID, amount, now))
		}
	}
	return nil
}

func (m *memoryMoney) openDebtRow(sellerID string) (*store.SellerDebt, int64) {
	balance := m.balanceOf(sellerID)
	if at := m.openAt(sellerID); at >= 0 {
		row := m.debts[at]
		return &row, balance
	}
	if balance >= 0 {
		return nil, balance
	}
	row, _ := m.settleDebt(balance, store.Entered{SellerID: sellerID}, time.Now())
	return row, balance
}

func (m *memoryMoney) tellBalance(c store.BalanceChange) {
	if !m.erased[c.SellerID] {
		m.balances = append(m.balances, c)
	}
}

func (r *InMemoryLedgerRepository) Erase(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.money.erased[userID] = true
}

func (r *InMemoryLedgerRepository) TellPayout(p store.PayoutRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.money.erased[p.SellerID] {
		r.money.payouts = append(r.money.payouts, p)
	}
}

func (r *InMemoryLedgerRepository) TellUnmatched(c store.UnmatchedChange) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.money.erased[c.BuyerID] {
		r.money.loose = append(r.money.loose, c)
	}
}

// AfterEntries mirrors SellerMoney.AfterEntries for batches that are booked already.
func (r *InMemoryLedgerRepository) AfterEntries(e store.Entered) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.money.afterEntries(e)
}

func (r *InMemoryLedgerRepository) OpenDebtRow(sellerID string) (*store.SellerDebt, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.money.openDebtRow(sellerID)
}

func (r *InMemoryLedgerRepository) Debts(sellerID string) []store.SellerDebt {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.DeleteFunc(slices.Clone(r.money.debts), func(d store.SellerDebt) bool { return d.SellerID != sellerID })
}

// Changes are the events that the Postgres stores would have written.
func (r *InMemoryLedgerRepository) Changes() ([]store.PayoutRequest, []store.BalanceChange, []store.UnmatchedChange) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.money.payouts), slices.Clone(r.money.balances), slices.Clone(r.money.loose)
}
