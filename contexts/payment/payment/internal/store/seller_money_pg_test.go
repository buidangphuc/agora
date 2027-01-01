package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func TestAnErasedReaderGetsNoEvent(t *testing.T) {
	payoutOf := func(id, seller string) store.PayoutRequest {
		return store.PayoutRequest{ID: id, SellerID: seller, Amount: 100, Status: store.PayoutStatusProcessing, Version: 2, UpdatedAt: time.Now()}
	}
	looseOf := func(id, buyer string) store.UnmatchedChange {
		return store.UnmatchedChange{ID: id, BuyerID: buyer, Amount: 100, Version: 1, At: time.Now()}
	}

	t.Run("postgres", func(t *testing.T) {
		pool := migratedPool(t)
		money := store.NewSellerMoney(newOutbox(t, pool), events.SellerMoneyRows())
		mustExec(t, pool, `INSERT INTO erased_accounts (user_id, erased_at)
			VALUES ('gone', now() - interval '30 days'), ('left', now() - interval '30 days')`)

		err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			for _, who := range []string{"gone", "S"} {
				if err := money.TellPayout(t.Context(), tx, payoutOf("p-"+who, who)); err != nil {
					return err
				}
				if err := writeAndLook(t.Context(), tx, money, entered(who, took("u-"+who, who, "o-"+who, 100))); err != nil {
					return err
				}
			}
			for _, who := range []string{"left", "B"} {
				if err := money.TellUnmatched(t.Context(), tx, looseOf("r-"+who, who)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if rows := debtRows(t, pool, "gone"); len(rows) != 1 {
			t.Errorf("the debt of the erased seller = %+v", rows)
		}
		rows, err := pool.Query(t.Context(), `SELECT aggregate_type || ' ' || aggregate_id || ' ' || event_type FROM `+outboxTable+` ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"SellerMoney S platform.payment.v1.PayoutChanged",
			"SellerMoney S platform.payment.v1.SellerBalanceChanged",
			"UnmatchedMoney r-B platform.payment.v1.UnmatchedMoneyChanged",
		}
		if !slices.Equal(got, want) {
			t.Errorf("outbox = %q", got)
		}
	})

	t.Run("memory", func(t *testing.T) {
		l := fake.NewInMemoryLedgerRepository()
		l.Erase("gone")
		l.Erase("left")
		for _, who := range []string{"gone", "S"} {
			l.TellPayout(payoutOf("p-"+who, who))
			b := took("u-"+who, who, "o-"+who, 100)
			if _, err := l.Book(b); err != nil {
				t.Fatal(err)
			}
			if err := l.AfterEntries(entered(who, []books.Batch{b}...)); err != nil {
				t.Fatal(err)
			}
		}
		for _, who := range []string{"left", "B"} {
			l.TellUnmatched(looseOf("r-"+who, who))
		}
		payouts, balances, loose := l.Changes()
		if len(l.Debts("gone")) != 1 || len(payouts) != 1 || payouts[0].SellerID != "S" ||
			len(balances) != 1 || balances[0].SellerID != "S" || len(loose) != 1 || loose[0].BuyerID != "B" {
			t.Errorf("payouts %+v balances %+v loose %+v", payouts, balances, loose)
		}
	})
}
