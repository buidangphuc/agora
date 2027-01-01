package fake

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheBooksInMemoryFollowTheRulesOfTheStore(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	stored := func(b books.Batch) (bool, error) {
		tx, err := pool.Begin(ctx)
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
	memory := NewInMemoryLedgerRepository().books

	sale, _ := books.Sale{OrderID: "o", SellerID: "s", Money: 1000, Commission: 50}.Batch()
	other := sale
	other.SellerID = "x"
	reordered := sale
	reordered.Lines = slices.Clone(sale.Lines)
	slices.Reverse(reordered.Lines)
	amounts := sale
	amounts.Lines = []books.Line{{Account: books.Seller, Amount: 940}, {Account: books.Commission, Amount: 60}, {Account: books.BuyerMoney, Amount: -1000}}
	unbalanced := sale
	unbalanced.ID, unbalanced.Lines = "sale:u", []books.Line{{Account: books.Seller, Amount: 1}}
	for i, b := range []books.Batch{
		sale, sale, reordered, other, amounts, unbalanced, books.PayoutBatch("p", "s", 0), books.PayoutBatch("q", "s", 10), books.FeeBatch("x", "r", 5),
	} {
		created, err := memory.write(b)
		wantCreated, wantErr := stored(b)
		if created != wantCreated || errors.Is(err, books.ErrBatchConflict) != errors.Is(wantErr, books.ErrBatchConflict) ||
			errors.Is(err, books.ErrUnbalanced) != errors.Is(wantErr, books.ErrUnbalanced) || (err == nil) != (wantErr == nil) {
			t.Errorf("call %d: memory %v, %v, store %v, %v", i, created, err, wantCreated, wantErr)
		}
	}
	ids := func(batches []books.Batch) (out []string) {
		for _, b := range batches {
			out = append(out, b.ID)
		}
		return out
	}
	if got := ids(memory.ofSeller("s")); !slices.Equal(got, []string{"sale:o", "payout:q"}) {
		t.Errorf("of the seller = %v", got)
	}
	if got := ids(memory.ofOrder("o")); !slices.Equal(got, []string{"sale:o"}) {
		t.Errorf("of the order = %v", got)
	}
	if _, ok := memory.released["o"]; ok {
		t.Error("a new order is released")
	}
	var balance int64
	if err := pool.QueryRow(ctx, `SELECT SUM(amount)::BIGINT FROM ledger_entries WHERE owner_id = 's'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	var inMemory int64
	for _, b := range memory.ofSeller("s") {
		for _, l := range b.Lines {
			if l.Account == books.Seller {
				inMemory += l.Amount
			}
		}
	}
	if balance != inMemory {
		t.Errorf("balance: store %d, memory %d", balance, inMemory)
	}
}
