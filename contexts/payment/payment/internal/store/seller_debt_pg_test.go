package store_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type toldChanges struct {
	mu       sync.Mutex
	payouts  []store.PayoutRequest
	balances []store.BalanceChange
	loose    []store.UnmatchedChange
}

func (c *toldChanges) money(t *testing.T, pool *pgxpool.Pool) *store.SellerMoney {
	t.Helper()
	row := func() outbox.Row {
		return outbox.Row{EventID: uuid.NewString(), AggregateType: "SellerMoney", AggregateID: "k", EventType: "test", Payload: []byte("x")}
	}
	return store.NewSellerMoney(newOutbox(t, pool), store.SellerMoneyRows{
		Payout: func(p store.PayoutRequest) (outbox.Row, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.payouts = append(c.payouts, p)
			return row(), nil
		},
		Balance: func(b store.BalanceChange) (outbox.Row, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.balances = append(c.balances, b)
			return row(), nil
		},
		Unmatched: func(u store.UnmatchedChange) (outbox.Row, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.loose = append(c.loose, u)
			return row(), nil
		},
	})
}

type debtBooks struct {
	seed    func(t *testing.T, batches ...books.Batch)
	apply   func(e store.Entered) error
	openRow func(t *testing.T, sellerID string) (*store.SellerDebt, int64)
	rows    func(t *testing.T, sellerID string) []store.SellerDebt
	told    func() []store.BalanceChange
	release func(t *testing.T, orderID, sellerID string)
}

func (b debtBooks) book(t *testing.T, e store.Entered) {
	t.Helper()
	if err := b.apply(e); err != nil {
		t.Fatalf("book %+v: %v", e, err)
	}
}

func inMemoryDebtBooks(*testing.T) debtBooks {
	l := fake.NewInMemoryLedgerRepository()
	seed := func(t *testing.T, batches ...books.Batch) {
		t.Helper()
		for _, b := range batches {
			if _, err := l.Book(b); err != nil {
				t.Fatalf("book %s: %v", b.ID, err)
			}
		}
	}
	return debtBooks{
		seed: seed,
		apply: func(e store.Entered) error {
			for _, b := range e.Batches {
				if _, err := l.Book(b); err != nil {
					return err
				}
			}
			return l.AfterEntries(e)
		},
		openRow: func(_ *testing.T, sellerID string) (*store.SellerDebt, int64) { return l.OpenDebtRow(sellerID) },
		rows:    func(_ *testing.T, sellerID string) []store.SellerDebt { return l.Debts(sellerID) },
		told:    func() []store.BalanceChange { _, balances, _ := l.Changes(); return balances },
		release: func(_ *testing.T, orderID, sellerID string) { l.Release(orderID, sellerID, time.Now()) },
	}
}

const lockOfSeller = `SELECT pg_advisory_xact_lock(hashtextextended('seller_ledger:' || $1, 0))`

func writeAndLook(ctx context.Context, tx pgx.Tx, money *store.SellerMoney, e store.Entered) error {
	if _, err := tx.Exec(ctx, lockOfSeller, e.SellerID); err != nil {
		return err
	}
	for _, b := range e.Batches {
		if _, err := books.Write(ctx, tx, b); err != nil {
			return err
		}
	}
	return money.AfterEntries(ctx, tx, e)
}

func debtRows(t *testing.T, pool *pgxpool.Pool, sellerID string) []store.SellerDebt {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT id, seller_id, cause, cause_batch_id, order_id, peak_amount, opened_at, closed_at
		FROM seller_debts WHERE seller_id = $1 ORDER BY opened_at`, sellerID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (store.SellerDebt, error) {
		var d store.SellerDebt
		var cause string
		err := row.Scan(&d.ID, &d.SellerID, &cause, &d.CauseBatchID, &d.OrderID, &d.PeakAmount, &d.OpenedAt, &d.ClosedAt)
		d.Cause = map[string]paymentv1.SellerDebtCause{"refund": byRefund, "correction": byCorrection}[cause]
		return d, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func postgresDebtBooks(t *testing.T) debtBooks {
	pool := migratedPool(t)
	told := &toldChanges{}
	money := told.money(t, pool)
	return debtBooks{
		seed: func(t *testing.T, batches ...books.Batch) {
			t.Helper()
			if err := storetest.Write(t.Context(), pool, batches...); err != nil {
				t.Fatal(err)
			}
		},
		apply: func(e store.Entered) error {
			ctx := context.Background()
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return writeAndLook(ctx, tx, money, e) })
		},
		openRow: func(t *testing.T, sellerID string) (*store.SellerDebt, int64) {
			t.Helper()
			var row *store.SellerDebt
			var balance int64
			err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				var err error
				row, balance, err = money.OpenDebtRow(t.Context(), tx, sellerID)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return row, balance
		},
		rows: func(t *testing.T, sellerID string) []store.SellerDebt { return debtRows(t, pool, sellerID) },
		told: func() []store.BalanceChange {
			told.mu.Lock()
			defer told.mu.Unlock()
			return slices.Clone(told.balances)
		},
		release: func(t *testing.T, orderID, sellerID string) {
			t.Helper()
			mustExec(t, pool, `INSERT INTO released_orders (order_id, seller_id, released_at) VALUES ($1, $2, now())`, orderID, sellerID)
		},
	}
}

var bothDebtBooks = map[string]func(*testing.T) debtBooks{"memory": inMemoryDebtBooks, "postgres": postgresDebtBooks}

func took(id, sellerID, orderID string, amount int64) books.Batch {
	return books.Batch{
		ID: "undo:" + id, Kind: books.KindUndo, SellerID: sellerID, OrderID: orderID, ReferenceID: id,
		Lines: []books.Line{{Account: books.Seller, Amount: -amount}, {Account: books.BuyerMoney, Amount: amount}},
	}
}

func entered(sellerID string, batches ...books.Batch) store.Entered {
	return store.Entered{SellerID: sellerID, Batches: batches}
}

func kinds(told []store.BalanceChange) []paymentv1.SellerBalanceChange {
	var out []paymentv1.SellerBalanceChange
	for _, c := range told {
		out = append(out, c.Change)
	}
	return out
}

func TestADebtThatNobodyNotedGetsItsRow(t *testing.T) {
	correction := books.CorrectionBatch(books.KindAdjustment, "adj", "S", "o1", 3000)
	for name, open := range bothDebtBooks {
		for way, later := range map[string]store.Entered{
			"sale":        entered("S", storetest.Sale("o2", "S", 3000)),
			"payout back": entered("S", books.PayoutBackBatch("p", "S", 3000)),
			"correction":  {SellerID: "S", Batches: []books.Batch{correction}, Reason: wrongBooking},
		} {
			t.Run(name+"/"+way, func(t *testing.T) {
				b := open(t)
				b.seed(t, storetest.Sale("o1", "S", 1000), books.PayoutBatch("p", "S", 3000), took("u", "S", "o1", 3000))
				b.book(t, later)
				rows := b.rows(t, "S")
				if len(rows) != 1 || rows[0].PeakAmount != 2000 || rows[0].CauseBatchID != "undo:u" || rows[0].OrderID != "o1" ||
					rows[0].Cause != byRefund || rows[0].ClosedAt != nil {
					t.Fatalf("rows = %+v", rows)
				}
				if got := kinds(b.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{debtOpened}) {
					t.Errorf("events = %v", got)
				}
			})
		}
		t.Run(name+"/repayment", func(t *testing.T) {
			b := open(t)
			b.seed(t, storetest.Sale("o1", "S", 1000), took("u", "S", "o1", 6000))
			row, balance := b.openRow(t, "S")
			rows := b.rows(t, "S")
			if balance != -5000 || row == nil || row.PeakAmount != 5000 || len(rows) != 1 || rows[0].ID != row.ID {
				t.Fatalf("balance %d row %+v rows %+v", balance, row, rows)
			}
			if again, _ := b.openRow(t, "S"); again == nil || again.ID != row.ID {
				t.Errorf("a second look gave %+v", again)
			}
			if none, balance := b.openRow(t, "T"); none != nil || balance != 0 {
				t.Errorf("a seller without a debt: %+v %d", none, balance)
			}
			if got := b.told(); len(got) != 0 {
				t.Errorf("events = %+v", got)
			}
		})
	}
}

func TestABalancedTransactionOpensNoDebt(t *testing.T) {
	for name, open := range bothDebtBooks {
		t.Run(name, func(t *testing.T) {
			b := open(t)
			compensation := books.Batch{
				ID: "u:compensation", Kind: books.KindCompensation, SellerID: "S", OrderID: "o1", ReferenceID: "u",
				Lines: []books.Line{{Account: books.Seller, Amount: 88135}, {Account: books.Compensation, Amount: -88135}},
			}
			b.book(t, entered("S", took("u", "S", "o1", 88135), compensation))
			if rows, told := b.rows(t, "S"), b.told(); len(rows) != 0 || len(told) != 0 {
				t.Errorf("rows %+v events %+v", rows, told)
			}
		})
	}
}

func TestADebtOpensRisesAndCloses(t *testing.T) {
	for name, open := range bothDebtBooks {
		t.Run(name, func(t *testing.T) {
			b := open(t)
			b.book(t, entered("S", took("u1", "S", "o1", 100)))
			b.book(t, entered("S", took("u2", "S", "o1", 150)))
			b.book(t, entered("S", storetest.Sale("o2", "S", 200)))
			b.book(t, entered("S", storetest.Sale("o3", "S", 60)))
			b.book(t, entered("S", took("u3", "S", "o3", 40)))
			rows := b.rows(t, "S")
			if len(rows) != 2 || rows[0].PeakAmount != 250 || rows[0].ClosedAt == nil || rows[0].ClosedAt.Before(rows[0].OpenedAt) ||
				rows[1].PeakAmount != 30 || rows[1].ClosedAt != nil {
				t.Fatalf("rows = %+v", rows)
			}
			told := b.told()
			if got := kinds(told); !slices.Equal(got, []paymentv1.SellerBalanceChange{debtOpened, debtClosed, debtOpened}) {
				t.Fatalf("events = %v", got)
			}
			if told[0].ID != rows[0].ID || told[0].Amount != 100 || told[1].Amount != 250 || told[2].ID != rows[1].ID || told[2].Amount != 30 {
				t.Errorf("events = %+v", told)
			}
		})
	}
}

func TestOnlyTheLateCreditTellsTheRelease(t *testing.T) {
	for name, open := range bothDebtBooks {
		t.Run(name, func(t *testing.T) {
			b := open(t)
			b.release(t, "o1", "S")
			b.book(t, entered("S", storetest.Sale("o1", "S", 5000)))
			told := b.told()
			if len(told) != 1 || told[0].Change != released || told[0].ID != "o1" || told[0].OrderID != "o1" || told[0].Amount != 5000 ||
				told[0].SellerID != "S" || told[0].At.IsZero() {
				t.Fatalf("events = %+v", told)
			}
			compensation := books.Batch{
				ID: "u:compensation", Kind: books.KindCompensation, SellerID: "S", OrderID: "o1", ReferenceID: "u",
				Lines: []books.Line{{Account: books.Seller, Amount: 700}, {Account: books.Compensation, Amount: -700}},
			}
			b.book(t, entered("S", compensation))
			b.book(t, store.Entered{
				SellerID: "S", Reason: wrongBooking,
				Batches: []books.Batch{books.CorrectionBatch(books.KindAdjustment, "adj", "S", "o1", 1000)},
			})
			if got := kinds(b.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{released, corrected}) {
				t.Errorf("events = %v", got)
			}
			b.book(t, entered("S", storetest.Sale("o2", "S", 400)))
			if got := kinds(b.told()); len(got) != 2 {
				t.Errorf("a sale of a held order was told: %v", got)
			}
		})
	}
}

func TestOneDebtIsOpenPerSeller(t *testing.T) {
	b := postgresDebtBooks(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Go(func() { errs <- b.apply(entered("S", took(string(rune('a'+i)), "S", "o1", 1000))) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	rows := b.rows(t, "S")
	if len(rows) != 1 || rows[0].PeakAmount != 8000 || rows[0].ClosedAt != nil {
		t.Fatalf("rows = %+v", rows)
	}
	if got := kinds(b.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{debtOpened}) {
		t.Errorf("events = %v", got)
	}
}

func TestAWriterThatWaitedClosesTheDebtInOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := migratedPool(t)
	money := (&toldChanges{}).money(t, pool)

	late, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = late.Rollback(context.Background()) }()
	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(context.Background()) }()
	if _, err := first.Exec(ctx, lockOfSeller, "S"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		err := writeAndLook(ctx, late, money, entered("S", storetest.Sale("o2", "S", 500)))
		if err == nil {
			err = late.Commit(ctx)
		}
		done <- err
	}()
	for waiting := 0; waiting == 0; time.Sleep(10 * time.Millisecond) {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeAndLook(ctx, first, money, entered("S", took("u", "S", "o1", 500))); err != nil {
		t.Fatal(err)
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	rows := debtRows(t, pool, "S")
	if len(rows) != 1 || rows[0].ClosedAt == nil || rows[0].ClosedAt.Before(rows[0].OpenedAt) {
		t.Fatalf("rows = %+v", rows)
	}
}
