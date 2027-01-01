package books_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

func write(p *pgxpool.Pool, b books.Batch) (bool, error) {
	ctx := context.Background()
	tx, err := p.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	created, err := books.Write(ctx, tx, b)
	if err != nil {
		return false, err
	}
	return created, tx.Commit(ctx)
}

func count(t *testing.T, p *pgxpool.Pool, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := p.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

const balanceSQL = `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account = 'seller' AND owner_id = $1`

func sale() books.Batch {
	b, _ := books.Sale{OrderID: "o", SellerID: "s", Money: 1000, Commission: 50, RateBps: 500}.Batch()
	return b
}

func TestABatchIsWrittenOnce(t *testing.T) {
	p := pool(t)
	for i, wantCreated := range []bool{true, false} {
		created, err := write(p, sale())
		if err != nil || created != wantCreated {
			t.Fatalf("write %d = %v, %v", i, created, err)
		}
	}
	fee := books.FeeBatch("s", "r", 10)
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for range 8 {
		wg.Go(func() {
			created, err := write(p, fee)
			if err != nil {
				t.Error(err)
			}
			results <- created
		})
	}
	wg.Wait()
	close(results)
	var made int
	for created := range results {
		if created {
			made++
		}
	}
	if made != 1 {
		t.Errorf("%d calls say that they wrote the batch, want 1", made)
	}
	if n := count(t, p, `SELECT count(*) FROM ledger_batches`); n != 2 {
		t.Errorf("batches = %d, want 2", n)
	}
	if n := count(t, p, `SELECT count(*) FROM ledger_entries`); n != 5 {
		t.Errorf("entries = %d, want 5", n)
	}
}

func TestAUsedKeyWithOtherContentIsRefused(t *testing.T) {
	p := pool(t)
	if _, err := write(p, sale()); err != nil {
		t.Fatal(err)
	}
	changes := map[string]func(*books.Batch){
		"another amount": func(b *books.Batch) {
			b.Lines = []books.Line{{Account: books.Seller, Amount: 940}, {Account: books.Commission, Amount: 60}, {Account: books.BuyerMoney, Amount: -1000}}
		},
		"another seller":    func(b *books.Batch) { b.SellerID = "x" },
		"another order":     func(b *books.Batch) { b.OrderID = "x" },
		"another reference": func(b *books.Batch) { b.ReferenceID = "x" },
		"one entry more": func(b *books.Batch) {
			b.Lines = append(slices.Clone(b.Lines), books.Line{Account: books.Bank, Amount: 1}, books.Line{Account: books.Fee, Amount: -1})
		},
	}
	for what, change := range changes {
		b := sale()
		change(&b)
		if created, err := write(p, b); created || !errors.Is(err, books.ErrBatchConflict) {
			t.Errorf("%s = %v, %v, want the conflict", what, created, err)
		}
	}
	if got := count(t, p, balanceSQL, "s"); got != 950 {
		t.Errorf("balance = %d, want 950", got)
	}
	if n := count(t, p, `SELECT count(*) FROM ledger_entries`); n != 3 {
		t.Errorf("entries = %d, want 3", n)
	}
}

func TestABatchThatDoesNotBalanceIsNotWritten(t *testing.T) {
	p := pool(t)
	for what, lines := range map[string][]books.Line{
		"a sum of 1":            {{Account: books.Seller, Amount: 100}, {Account: books.Bank, Amount: -99}},
		"a line of 0":           {{Account: books.Seller, Amount: 0}},
		"two lines per account": {{Account: books.Bank, Amount: 1}, {Account: books.Bank, Amount: -1}},
	} {
		b := sale()
		b.Lines = lines
		if _, err := write(p, b); !errors.Is(err, books.ErrUnbalanced) {
			t.Errorf("%s = %v, want the unbalanced error", what, err)
		}
	}
	empty := books.PayoutBatch("p", "s", 0)
	if created, err := write(p, empty); created || err != nil {
		t.Errorf("an empty batch = %v, %v", created, err)
	}
	if n := count(t, p, `SELECT count(*) FROM ledger_batches`); n != 0 {
		t.Errorf("batches = %d, want 0", n)
	}
}

func TestTheDatabaseRefusesAnUnbalancedBatch(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	if _, err := write(p, sale()); err != nil {
		t.Fatal(err)
	}
	refused := func(what string, statements ...string) {
		t.Helper()
		tx, err := p.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range statements {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
		}
		var pgErr *pgconn.PgError
		if err := tx.Commit(ctx); !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "ledger_entries_balance_check" {
			t.Errorf("%s: commit = %v", what, err)
		}
	}
	refused("two entries of +100 and -99",
		`INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ('x', 'sale', 's', 'o', 'o')`,
		`INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('x', 'seller', 's', 'o', 100), ('x', 'bank', '', 'o', -99)`)
	refused("an amount changed", `UPDATE ledger_entries SET amount = 40 WHERE batch_id = 'sale:o' AND account = 'commission'`)
	refused("an entry moved to another batch",
		`INSERT INTO ledger_batches (batch_id, kind, seller_id, reference_id) VALUES ('y', 'fee', 's', 'r')`,
		`UPDATE ledger_entries SET batch_id = 'y' WHERE batch_id = 'sale:o' AND account = 'commission'`,
		`INSERT INTO ledger_entries (batch_id, account, owner_id, amount) VALUES ('y', 'bank', '', -50)`)
	refused("one entry deleted", `DELETE FROM ledger_entries WHERE batch_id = 'sale:o' AND account = 'commission'`)
	if got := count(t, p, balanceSQL, "s"); got != 950 {
		t.Errorf("balance = %d, want 950", got)
	}
}

func TestAPayoutComesBackInOneWayOnly(t *testing.T) {
	p := pool(t)
	back := func(id string) books.Batch { return books.PayoutBackBatch(id, "s", 100) }
	unclaimed := func(id string) books.Batch { return books.PayoutUnclaimedBatch(id, "s", 100) }
	for _, c := range []struct{ first, second books.Batch }{{back("p"), unclaimed("p")}, {unclaimed("q"), back("q")}} {
		if created, err := write(p, c.first); err != nil || !created {
			t.Fatalf("%s = %v, %v", c.first.Kind, created, err)
		}
		if _, err := write(p, c.second); !errors.Is(err, books.ErrBatchConflict) {
			t.Errorf("%s after %s = %v, want the conflict", c.second.Kind, c.first.Kind, err)
		}
		stored := count(t, p, `SELECT count(*) FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
			WHERE b.batch_id = $1 AND b.kind = $2`, c.first.ID, string(c.first.Kind))
		if stored != 2 {
			t.Errorf("%s: %d entries stored, want 2", c.first.Kind, stored)
		}
	}
}

func TestEveryKindAndAccountIsStored(t *testing.T) {
	p := pool(t)
	u := books.Undo{ID: "rpc:1", OrderID: "o", SellerID: "s", Channel: byProvider, Money: 1, Goods: 1}
	cash := books.Undo{ID: "rpc:2", OrderID: "c", SellerID: "s", Channel: inCash, Xu: 1, Money: 1, Goods: 2}
	online, _ := books.Sale{OrderID: "o", SellerID: "s", Money: 1, Xu: 1, Voucher: 1, Commission: 1}.Batch()
	cod, _ := books.Sale{OrderID: "c", SellerID: "s", Xu: 1, Cash: true}.Batch()
	undo, _ := u.Batch(0)
	codUndo, _ := cash.Batch(0)
	comp, _ := u.Compensation(1)
	compCash, _ := u.CompensationCash()
	compBack, _ := u.CompensationBack(1)
	all := []books.Batch{
		online, cod, undo, codUndo, comp, compCash, compBack,
		books.PayoutBatch("p", "s", 1), books.PayoutBackBatch("p", "s", 1), books.FeeBatch("s", "r", 1),
		books.PayoutUnclaimedBatch("q", "s", 1),
		books.CorrectionBatch(books.KindAdjustment, "a", "s", "o", -1),
		books.CorrectionBatch(books.KindRepayment, "b", "s", "", 1),
		books.CorrectionBatch(books.KindWriteOff, "c", "s", "", 1),
	}
	kinds := map[books.Kind]bool{}
	for _, b := range all {
		if created, err := write(p, b); err != nil || !created {
			t.Fatalf("%s = %v, %v", b.ID, created, err)
		}
		kinds[b.Kind] = true
	}
	var def string
	if err := p.QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'ledger_batches_kind_check'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	stored := regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(def, -1)
	if len(stored) != len(kinds) {
		t.Errorf("the database knows %d kinds, the code %d", len(stored), len(kinds))
	}
	for _, m := range stored {
		if !kinds[books.Kind(m[1])] {
			t.Errorf("no batch of kind %s", m[1])
		}
	}
}
