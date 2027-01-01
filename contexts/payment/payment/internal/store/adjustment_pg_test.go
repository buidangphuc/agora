package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

type correctionRig struct {
	store.CorrectionStore
	pool  *pgxpool.Pool
	seed  func(t *testing.T, batches ...books.Batch)
	lines func(t *testing.T, batchID string) []books.Line
}

func memoryCorrections(*testing.T) correctionRig {
	ledger := fake.NewInMemoryLedgerRepository()
	settlement := fake.NewInMemorySettlementLedger(fake.NewInMemoryPaymentRepository(), ledger)
	corrections := fake.NewInMemoryCorrections(settlement, fake.NewInMemoryWalletRepository(ledger))
	return correctionRig{
		CorrectionStore: corrections,
		seed: func(t *testing.T, batches ...books.Batch) {
			t.Helper()
			for _, b := range batches {
				if _, err := ledger.Book(b); err != nil {
					t.Fatalf("book %s: %v", b.ID, err)
				}
			}
		},
		lines: func(_ *testing.T, batchID string) []books.Line { return corrections.Lines(batchID) },
	}
}

func postgresCorrections(t *testing.T) correctionRig {
	pool := migratedPool(t)
	return correctionRig{
		CorrectionStore: store.NewPostgresCorrections(pool, storetest.Money(pool)),
		pool:            pool,
		seed: func(t *testing.T, batches ...books.Batch) {
			t.Helper()
			if err := storetest.Write(t.Context(), pool, batches...); err != nil {
				t.Fatal(err)
			}
		},
		lines: func(t *testing.T, batchID string) []books.Line {
			t.Helper()
			rows, err := pool.Query(context.Background(), `SELECT account, amount FROM ledger_entries WHERE batch_id = $1 ORDER BY account DESC`, batchID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []books.Line
			for rows.Next() {
				var l books.Line
				if err := rows.Scan(&l.Account, &l.Amount); err != nil {
					t.Fatal(err)
				}
				out = append(out, l)
			}
			return out
		},
	}
}

var bothCorrections = map[string]func(*testing.T) correctionRig{"memory": memoryCorrections, "postgres": postgresCorrections}

func ofBatch(key, sellerID, batchID string, amount, balance int64) store.AdjustmentAsked {
	return store.AdjustmentAsked{
		Key: key, SellerID: sellerID, Amount: amount, Reason: wrongBooking, CorrectsBatchID: batchID,
		ExpectedBalance: balance, RequestedBy: "fp",
	}
}

func TestACorrectionIsOneBalancedBatch(t *testing.T) {
	for name, open := range bothCorrections {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.seed(t, storetest.Sale("o1", "S", 5000))

			got, err := r.CreateAdjustment(t.Context(), ofBatch("k1", "S", "sale:o1", -2000, 5000))
			if err != nil {
				t.Fatal(err)
			}
			if got.OrderID != "o1" || got.Amount != -2000 || got.AlreadyBooked || got.CreatedAt.IsZero() {
				t.Errorf("adjustment = %+v", got)
			}
			lines := r.lines(t, "adjustment:"+got.ID)
			slices.SortFunc(lines, func(a, b books.Line) int { return int(a.Amount - b.Amount) })
			want := []books.Line{{Account: books.Seller, Amount: -2000}, {Account: books.Adjustment, Amount: 2000}}
			if !slices.Equal(lines, want) {
				t.Errorf("lines = %+v", lines)
			}
		})
	}
}

func TestACorrectionIsBookedOnce(t *testing.T) {
	for name, open := range bothCorrections {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.seed(t, storetest.Sale("o1", "S", 5000))
			asked := ofBatch("k1", "S", "sale:o1", -2000, 5000)
			first, err := r.CreateAdjustment(t.Context(), asked)
			if err != nil {
				t.Fatal(err)
			}

			again, err := r.CreateAdjustment(t.Context(), asked)
			if err != nil || !again.AlreadyBooked || again.ID != first.ID {
				t.Errorf("repeat = %+v, %v", again, err)
			}
			other := asked
			other.Amount = -1
			if _, err := r.CreateAdjustment(t.Context(), other); !errors.Is(err, store.ErrAdjustmentKeyTaken) {
				t.Errorf("other content: %v", err)
			}
			if _, err := r.CreateAdjustment(t.Context(), ofBatch("k2", "S", "sale:o1", -2000, 3000)); !errors.Is(err, store.ErrAdjustmentAlreadyMade) {
				t.Errorf("another key: %v", err)
			}
			if _, total, err := r.ListAdjustments(t.Context(), "", store.ListPosition{}, 10); err != nil || total != 1 {
				t.Errorf("total = %d, %v", total, err)
			}
		})
	}
}
