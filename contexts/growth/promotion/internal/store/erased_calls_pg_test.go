package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

type userCall struct {
	call func(context.Context, *testing.T, *pgxpool.Pool) error
	rows string
}

var callsOfAUser = map[string]userCall{
	"create a shop voucher": {
		call: func(ctx context.Context, t *testing.T, p *pgxpool.Pool) error {
			_, err := store.NewPostgresVoucherRepository(p).Create(ctx, store.Voucher{Code: "SHOP", Scope: 1, SellerID: "U"})
			return err
		},
		rows: `SELECT count(*) FROM vouchers WHERE seller_id = 'U'`,
	},
	"reserve a voucher": {
		call: func(ctx context.Context, _ *testing.T, p *pgxpool.Pool) error {
			_, _, err := store.NewPostgresReservationRepository(p).Create(ctx, store.Reservation{ReservationID: "r1", VoucherID: "v1", BuyerID: "U"})
			return err
		},
		rows: `SELECT count(*) FROM voucher_reservations WHERE buyer_id = 'U'`,
	},
	"reserve a limited voucher": {
		call: func(ctx context.Context, _ *testing.T, p *pgxpool.Pool) error {
			_, _, err := store.NewPostgresReservationRepository(p).CreateGuarded(ctx, store.Reservation{ReservationID: "r1", VoucherID: "v1", BuyerID: "U"}, store.ReserveGuard{PerUserLimit: 1}, erasedAt)
			return err
		},
		rows: `SELECT count(*) FROM voucher_reservations WHERE buyer_id = 'U'`,
	},
	"save a voucher": {
		call: func(ctx context.Context, _ *testing.T, p *pgxpool.Pool) error {
			return store.NewPostgresVoucherRepository(p).Save(ctx, "U", "v1", erasedAt, 100)
		},
		rows: `SELECT count(*) FROM voucher_saves WHERE user_id = 'U'`,
	},
	"create a flash sale": {
		call: func(ctx context.Context, t *testing.T, p *pgxpool.Pool) error {
			_, err := store.NewPostgresFlashSaleRepository(p).Create(ctx, store.FlashSaleCampaign{ListingID: "l1", SellerID: "U"})
			return err
		},
		rows: `SELECT count(*) FROM flash_sale_campaigns WHERE seller_id = 'U'`,
	},
	"create a flash sale with an idempotency key": {
		call: func(ctx context.Context, t *testing.T, p *pgxpool.Pool) error {
			_, _, err := store.NewPostgresFlashSaleRepository(p).CreateIdempotent(ctx, "U", "key", "hash", store.FlashSaleCampaign{ListingID: "l1", SellerID: "seller"}, erasedAt)
			return err
		},
		rows: `SELECT count(*) FROM campaign_idempotency WHERE actor_id = 'U'`,
	},
	"change a subscription": {
		call: func(ctx context.Context, _ *testing.T, p *pgxpool.Pool) error {
			return store.NewPostgresSubscriptionRepository(p).WithSellerLock(ctx, "U", func(context.Context, store.SubscriptionTx) error { return nil })
		},
		rows: `SELECT count(*) FROM seller_subscriptions WHERE seller_id = 'U'`,
	},
	"create an ad campaign": {
		call: func(ctx context.Context, _ *testing.T, p *pgxpool.Pool) error {
			_, err := store.NewPostgresAdCampaignRepository(p).Create(ctx, store.AdCampaign{SellerID: "U", ListingID: "l1"})
			return err
		},
		rows: `SELECT count(*) FROM ad_campaigns WHERE seller_id = 'U' AND id <> 'old'`,
	},
}

func seedCalls(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO ad_campaigns (id, seller_id, listing_id) VALUES ('old', 'U', 'l1');
		INSERT INTO vouchers (id, code, scope, quota) VALUES ('v1', 'SALE', 2, 10)`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func waitBlockedOrDone(t *testing.T, pool *pgxpool.Pool, blocked int, done chan error) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if len(done) > 0 || erasureCount(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE cardinality(pg_blocking_pids(pid)) > 0`) >= blocked {
			return
		}
	}
	t.Fatalf("no %d waiting backends and no result", blocked)
}

func resultOf(t *testing.T, name string, done chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not finish", name)
		return nil
	}
}

func TestACallDuringTheErasureOfItsUserStoresNothing(t *testing.T) {
	for name, tc := range callsOfAUser {
		t.Run(name, func(t *testing.T) {
			pool := seedCalls(t)
			hold, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = hold.Rollback(context.WithoutCancel(t.Context())) }()
			if _, err := hold.Exec(t.Context(), `SELECT 1 FROM ad_campaigns WHERE id = 'old' FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			erasure, call := make(chan error, 1), make(chan error, 1)
			go func() { erasure <- store.NewPostgresErasureRepository(pool).EraseUser(t.Context(), "U", erasedAt) }()
			waitBlockedOrDone(t, pool, 1, erasure)
			go func() { call <- tc.call(t.Context(), t, pool) }()
			waitBlockedOrDone(t, pool, 2, call)
			if err := hold.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}

			if err := resultOf(t, "erasure", erasure); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}
			if err := resultOf(t, name, call); !errors.Is(err, store.ErrUserErased) {
				t.Errorf("%s = %v, want the erased refusal", name, err)
			}
			if n := erasureCount(t, pool, tc.rows); n != 0 {
				t.Errorf("%s stored %d rows for the erased user, want 0", name, n)
			}
		})
	}
}

func TestTheCallsWorkForAUserWhoIsNotErased(t *testing.T) {
	for name, tc := range callsOfAUser {
		t.Run(name, func(t *testing.T) {
			pool := seedCalls(t)
			if err := store.NewPostgresErasureRepository(pool).EraseUser(t.Context(), "somebody-else", erasedAt); err != nil {
				t.Fatal(err)
			}
			if err := tc.call(t.Context(), t, pool); err != nil {
				t.Errorf("%s = %v, want success", name, err)
			}
			if n := erasureCount(t, pool, tc.rows); n != 1 {
				t.Errorf("%s stored %d rows, want 1", name, n)
			}
		})
	}
}
