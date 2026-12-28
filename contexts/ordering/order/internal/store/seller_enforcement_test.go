package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type sellerBanRepo interface {
	store.OrderRepository
	SetSellerBanned(ctx context.Context, sellerID string, banned bool, changedAt time.Time) error
}

func eachBanRepo(t *testing.T, run func(t *testing.T, repo sellerBanRepo)) {
	t.Helper()
	for name, open := range map[string]func(*testing.T) sellerBanRepo{
		"postgres": func(t *testing.T) sellerBanRepo {
			pool := pgPool(t)
			return store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
		},
		"fake": func(*testing.T) sellerBanRepo { return fake.NewInMemoryOrderRepository() },
	} {
		t.Run(name, func(t *testing.T) { run(t, open(t)) })
	}
}

func sellerOrder(t *testing.T, repo store.OrderRepository, seller string, path ...store.OrderStatus) string {
	t.Helper()
	ctx := context.Background()
	o, err := repo.CreateOrder(ctx, store.Order{
		BuyerID: "b", SellerID: seller, TotalAmount: 10, PaymentMethod: store.CodPaymentMethod,
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	from := store.OrderStatusPending
	for _, to := range path {
		mustMove(t, repo, o.ID, to, from)
		from = to
	}
	return o.ID
}

func setBan(t *testing.T, repo sellerBanRepo, seller string, banned bool, at time.Time) {
	t.Helper()
	if err := repo.SetSellerBanned(context.Background(), seller, banned, at); err != nil {
		t.Fatal(err)
	}
}

func cancellable(t *testing.T, repo store.OrderRepository, limit int) []string {
	t.Helper()
	got, err := repo.ListCancellableOfBannedSellers(context.Background(), limit)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for _, o := range got {
		ids = append(ids, o.ID)
	}
	return ids
}

func TestOnlyTheNewestStatusOfASellerCounts(t *testing.T) {
	eachBanRepo(t, func(t *testing.T, repo sellerBanRepo) {
		id := sellerOrder(t, repo, "s1")
		at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
		for _, step := range []struct {
			name   string
			banned bool
			at     time.Time
			want   int
		}{
			{"banned", true, at, 1},
			{"redelivered", true, at, 1},
			{"older reinstatement", false, at.Add(-time.Minute), 1},
			{"same instant", false, at, 1},
			{"newer reinstatement", false, at.Add(time.Minute), 0},
			{"redelivered old ban", true, at, 0},
		} {
			setBan(t, repo, "s1", step.banned, step.at)
			if got := cancellable(t, repo, 10); len(got) != step.want || (step.want == 1 && got[0] != id) {
				t.Fatalf("%s: cancellable = %v, want %d", step.name, got, step.want)
			}
		}
	})
}

func TestOnlyUnshippedOrdersOfBannedSellersAreCancellable(t *testing.T) {
	eachBanRepo(t, func(t *testing.T, repo sellerBanRepo) {
		pending := sellerOrder(t, repo, "banned")
		settled := sellerOrder(t, repo, "banned", store.OrderStatusPaid)
		sellerOrder(t, repo, "banned", store.OrderStatusShipped)
		sellerOrder(t, repo, "banned", store.OrderStatusShipped, store.OrderStatusCompleted)
		sellerOrder(t, repo, "banned", store.OrderStatusCancelled)
		sellerOrder(t, repo, "allowed")
		sellerOrder(t, repo, "unknown", store.OrderStatusPaid)
		setBan(t, repo, "banned", true, time.Now())
		setBan(t, repo, "allowed", false, time.Now())

		if got := cancellable(t, repo, 10); len(got) != 2 || got[0] != pending || got[1] != settled {
			t.Fatalf("cancellable = %v, want %s then %s", got, pending, settled)
		}
		if got := cancellable(t, repo, 1); len(got) != 1 || got[0] != pending {
			t.Fatalf("first page = %v, want the oldest order %s", got, pending)
		}
	})
}

func TestNoPaymentReminderForAnOrderOfABannedSeller(t *testing.T) {
	eachBanRepo(t, func(t *testing.T, repo sellerBanRepo) {
		ctx := context.Background()
		due := time.Now().Add(time.Hour)
		o := newUnpaid(ctx, t, repo, paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO, &due)
		reminded := func() bool {
			t.Helper()
			got, err := repo.FindReminderDue(ctx, time.Now(), reminderOffset, 100)
			if err != nil {
				t.Fatal(err)
			}
			return ids(got)[o.ID]
		}
		if !reminded() {
			t.Fatal("setup: the order must be due a reminder")
		}
		setBan(t, repo, o.SellerID, true, time.Now())
		if reminded() {
			t.Fatal("the buyer is asked to pay an order that is about to be cancelled")
		}
		setBan(t, repo, o.SellerID, false, time.Now().Add(time.Minute))
		if !reminded() {
			t.Fatal("after the ban is lifted the order is due a reminder again")
		}
	})
}

func TestEraseUserDeletesTheStoredBan(t *testing.T) {
	r := newErasureRig(t)
	setBan(t, r.repo, "u", true, time.Now())
	setBan(t, r.repo, "w", true, time.Now())
	if err := r.repo.EraseUser(context.Background(), "u"); err != nil {
		t.Fatal(err)
	}
	if n := r.count(`SELECT count(*) FROM seller_enforcement WHERE seller_id = 'u'`); n != 0 {
		t.Fatalf("%d rows of the erased user, want 0", n)
	}
	if n := r.count(`SELECT count(*) FROM seller_enforcement`); n != 1 {
		t.Fatalf("%d rows of other users, want 1", n)
	}
}

func TestSellerEnforcementKeepsOneCompleteRowPerSeller(t *testing.T) {
	pool := pgPool(t)
	mustExec(t, pool, `INSERT INTO seller_enforcement (seller_id, banned, changed_at) VALUES ('s1', true, now())`)
	for _, q := range []string{
		`INSERT INTO seller_enforcement (seller_id, banned, changed_at) VALUES ('s1', false, now())`,
		`INSERT INTO seller_enforcement (seller_id, changed_at) VALUES ('s2', now())`,
		`INSERT INTO seller_enforcement (seller_id, banned) VALUES ('s3', true)`,
	} {
		if _, err := pool.Exec(t.Context(), q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}
