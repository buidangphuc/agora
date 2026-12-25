package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func TestEraseUserEndsTheShopVouchersAndFlashSales(t *testing.T) {
	// PRO-25
	pool := newTestPool(t)
	repo := store.NewPostgresErasureRepository(pool)
	vouchers, flash := store.NewPostgresVoucherRepository(pool), store.NewPostgresFlashSaleRepository(pool)
	seedErasureVoucher(t, pool, "v-u", "SHOP-U", store.VoucherKindStandard, "", "U")
	seedErasureVoucher(t, pool, "v-w", "SHOP-W", store.VoucherKindStandard, "", "W")
	for _, id := range []string{"v-u", "v-w"} {
		if err := vouchers.Save(t.Context(), "B", id, erasedAt, 100); err != nil {
			t.Fatalf("save %s: %v", id, err)
		}
	}
	hour := time.Hour
	for _, c := range []struct {
		id, seller   string
		starts, ends time.Duration
		cancelled    *time.Time
	}{
		{"running", "U", -hour, hour, nil},
		{"planned", "U", hour, 2 * hour, nil},
		{"ended", "U", -2 * hour, -hour, nil},
		{"cancelled", "U", -hour, hour, new(erasedAt.Add(-time.Minute))},
		{"other", "W", -hour, hour, nil},
	} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO flash_sale_campaigns (id, listing_id, seller_id, sale_price, stock_cap, starts_at, ends_at, cancelled_at)
			VALUES ($1, 'l-' || $1, $2, 1000, 5, $3, $4, $5)`, c.id, c.seller, erasedAt.Add(c.starts), erasedAt.Add(c.ends), c.cancelled); err != nil {
			t.Fatalf("seed flash sale %s: %v", c.id, err)
		}
	}
	keptSales := func() string {
		return rowJSON(t, pool, `SELECT row_to_json(f)::text FROM flash_sale_campaigns f WHERE id IN ('ended', 'cancelled', 'other')`)
	}
	before := keptSales()

	for range 2 {
		if err := repo.EraseUser(t.Context(), "U", erasedAt); err != nil {
			t.Fatalf("EraseUser: %v", err)
		}
	}

	saved, err := vouchers.ListForUser(t.Context(), "B", erasedAt, 10)
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(saved) != 1 || saved[0].ID != "v-w" {
		t.Errorf("saved vouchers of the buyer = %+v, want only v-w", saved)
	}
	v, err := vouchers.GetByID(t.Context(), "v-u")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if v.Active || !v.DeactivatedAt.Equal(erasedAt) {
		t.Errorf("shop voucher of U: active=%v deactivated_at=%v, want false and %v", v.Active, v.DeactivatedAt, erasedAt)
	}

	active, err := flash.ListActive(t.Context(), erasedAt, 10, 0)
	if err != nil {
		t.Fatalf("ListActive: %v", err)
	}
	if slices.ContainsFunc(active, func(c store.FlashSaleCampaign) bool { return c.SellerID == "U" }) || len(active) != 1 {
		t.Errorf("active flash sales = %+v, want only the one of W", active)
	}
	for _, id := range []string{"running", "planned"} {
		c, err := flash.GetByID(t.Context(), id)
		if err != nil {
			t.Fatalf("GetByID(%s): %v", id, err)
		}
		if !c.CancelledAt.Equal(erasedAt) {
			t.Errorf("flash sale %s cancelled_at = %v, want %v", id, c.CancelledAt, erasedAt)
		}
	}
	if got := keptSales(); got != before {
		t.Errorf("ended, cancelled or foreign flash sales changed:\nbefore %s\nafter  %s", before, got)
	}
}
