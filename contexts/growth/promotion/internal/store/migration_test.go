package store_test

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func schemaObjects(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT 'column ' || attnum || ' ' || attname || ' ' || format_type(atttypid, atttypmod) || ' notnull=' || attnotnull || ' default=' || COALESCE(pg_get_expr(d.adbin, d.adrelid), '')
		FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = to_regclass($1::text) AND a.attnum > 0 AND NOT a.attisdropped
		UNION ALL
		SELECT 'index ' || replace(indexdef, schemaname || '.', '') FROM pg_indexes WHERE schemaname = current_schema() AND tablename = $1::text
		ORDER BY 1`, table)
	if err != nil {
		t.Fatalf("inspect %s: %v", table, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read schema of %s: %v", table, err)
	}
	return out
}

func columnsOf(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT column_name::text FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 ORDER BY 1`, table)
	if err != nil {
		t.Fatalf("inspect %s: %v", table, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read columns of %s: %v", table, err)
	}
	return out
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

// Scenario: Migration applies and rolls back.
func TestPostgresFlashHoldMigrationRoundTrip(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	files := os.DirFS(testkit.UnitMigrations(t))
	ups, err := fs.Glob(files, "*.up.sql")
	if err != nil || len(ups) == 0 {
		t.Fatalf("up migrations = %v err=%v, want at least one", ups, err)
	}
	apply := func(name string) {
		t.Helper()
		body, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(t.Context(), string(body)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	relations := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_class
			WHERE relnamespace = current_schema()::regnamespace AND relname NOT LIKE 'schema_migrations%'`).Scan(&n); err != nil {
			t.Fatalf("count relations: %v", err)
		}
		return n
	}

	created := relations()
	if created == 0 || len(columnsOf(t, pool, "flash_sale_holds")) == 0 {
		t.Fatalf("relations after up = %d, want the tables of the service with flash_sale_holds", created)
	}
	for i := len(ups) - 1; i >= 0; i-- {
		apply(strings.TrimSuffix(ups[i], ".up.sql") + ".down.sql")
	}
	if n := relations(); n != 0 {
		t.Fatalf("relations after every down migration = %d, want 0", n)
	}
	for _, up := range ups {
		apply(up)
	}
	if n := relations(); n != created {
		t.Fatalf("relations after up again = %d, want %d", n, created)
	}
}

func TestTheCodeAndStatusMigrationCleansOldRows(t *testing.T) {
	pool := openPool(t, testkit.EmptyDB(t).Owner)
	files := os.DirFS(testkit.UnitMigrations(t))
	ups, err := fs.Glob(files, "*.up.sql")
	if err != nil {
		t.Fatalf("up migrations: %v", err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	apply := func(name string) {
		t.Helper()
		body, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		exec(string(body))
	}
	const cleaning = "0006_code_format_and_status_checks.up.sql"
	for _, up := range ups {
		if up < cleaning {
			apply(up)
		}
	}
	long := strings.Repeat("A", 40)
	for id, code := range map[string]string{
		"welcome": "NU-ABC123", "hyphen": "SAVE-10", "underscore": "SAVE_10",
		"dashed": "OK-10", "clean": "OK10", "short": "A", "long": long,
	} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ($1, $2)`, id, code); err != nil {
			t.Fatalf("insert %s: %v", code, err)
		}
	}
	exec(`INSERT INTO voucher_reservations (id, reservation_id, voucher_id, buyer_id, expires_at, status) VALUES ('r1', 'res-1', 'clean', 'b1', now(), 'odd');
		INSERT INTO flash_sale_campaigns (id, listing_id, sale_price) VALUES ('c1', 'l1', 10);
		INSERT INTO flash_sale_holds (reservation_id, campaign_id, listing_id, quantity, status, expires_at) VALUES ('h1', 'c1', 'l1', 1, 'odd', now());
		INSERT INTO seller_subscriptions (id, seller_id, plan_id, status) VALUES ('s1', 'seller-1', 'plan_pro', 'odd');
		INSERT INTO promotion_account_status (user_id, status, changed_at) VALUES ('u1', 'odd', now());
		INSERT INTO promotion_shop_status (shop_id, owner_id, status, version) VALUES ('sh1', 'u1', 'odd', 1);
		INSERT INTO new_user_voucher_state (user_id, verdict, updated_at) VALUES ('u1', 'odd', now());
		INSERT INTO ad_campaigns (id, listing_id, status) VALUES ('a1', 'l1', 9)`)

	apply(cleaning)

	read := func(sql string, args ...any) string {
		t.Helper()
		var got string
		if err := pool.QueryRow(t.Context(), sql, args...).Scan(&got); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return got
	}
	hashed := regexp.MustCompile(`^V[0-9A-F]{31}$`)
	for id, want := range map[string]string{"welcome": "NUABC123", "clean": "OK10", "hyphen": "", "underscore": "", "dashed": "", "short": "", "long": ""} {
		got := read(`SELECT code FROM vouchers WHERE id = $1`, id)
		if want != "" && got != want {
			t.Errorf("code of %s = %q, want %q", id, got, want)
		}
		if want == "" && !hashed.MatchString(got) {
			t.Errorf("code of %s = %q, want V and 31 hex digits", id, got)
		}
	}
	for sql, want := range map[string]string{
		`SELECT status FROM voucher_reservations`:     "released",
		`SELECT status FROM flash_sale_holds`:         "released",
		`SELECT status FROM seller_subscriptions`:     "expired",
		`SELECT status FROM promotion_account_status`: "active",
		`SELECT status FROM promotion_shop_status`:    "active",
		`SELECT verdict FROM new_user_voucher_state`:  "",
		`SELECT status::text FROM ad_campaigns`:       "3",
	} {
		if got := read(sql); got != want {
			t.Errorf("%s = %q, want %q", sql, got, want)
		}
	}
}

func TestNewVoucherDefaults(t *testing.T) {
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ('v1', 'NEW10')`); err != nil {
		t.Fatalf("insert voucher: %v", err)
	}
	var owner string
	var kind, perUser int32
	var newUserOnly, active bool
	var deactivatedAt *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT owner_user_id, kind, per_user_limit, new_user_only, active, deactivated_at FROM vouchers WHERE id = 'v1'`).
		Scan(&owner, &kind, &perUser, &newUserOnly, &active, &deactivatedAt); err != nil {
		t.Fatalf("read voucher: %v", err)
	}
	if owner != "" || kind != 1 || perUser != 0 || newUserOnly {
		t.Errorf("voucher = owner %q kind %d per_user_limit %d new_user_only %v, want '' 1 0 false", owner, kind, perUser, newUserOnly)
	}
	if !active || deactivatedAt != nil {
		t.Errorf("voucher active=%v deactivated_at=%v, want true and NULL", active, deactivatedAt)
	}
}

func TestNewUserVoucherStateKeepsNoReferralCode(t *testing.T) {
	want := []string{"has_code", "issued_at", "registered", "registered_at", "updated_at", "user_id", "verdict"}
	if got := columnsOf(t, newTestPool(t), "new_user_voucher_state"); !slices.Equal(got, want) {
		t.Fatalf("new_user_voucher_state columns = %v, want %v: only has_code, never the referral code", got, want)
	}
}

func TestNewReservationIsUnbound(t *testing.T) {
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ('v1', 'NEW10');
		INSERT INTO voucher_reservations (id, reservation_id, voucher_id, buyer_id, expires_at) VALUES ('r1', 'res-1', 'v1', 'b1', now())`); err != nil {
		t.Fatalf("insert reservation: %v", err)
	}
	var orderID string
	var boundAt *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT order_id, bound_at FROM voucher_reservations WHERE id = 'r1'`).Scan(&orderID, &boundAt); err != nil {
		t.Fatalf("read reservation: %v", err)
	}
	if orderID != "" || boundAt != nil {
		t.Fatalf("reservation = order_id %q bound_at %v, want '' and NULL", orderID, boundAt)
	}
}

func TestReservationLiveIndexExists(t *testing.T) {
	var def string
	if err := newTestPool(t).QueryRow(t.Context(), `SELECT COALESCE(max(indexdef), '') FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname = 'voucher_reservations_live_idx'`).Scan(&def); err != nil {
		t.Fatalf("inspect index: %v", err)
	}
	if !strings.Contains(def, "(voucher_id) WHERE (status = 'reserved'::text)") {
		t.Fatalf("voucher_reservations_live_idx = %q, want a partial index on the reserved holds of a voucher", def)
	}
}

func TestCampaignWithoutSellerIsUnassigned(t *testing.T) {
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO flash_sale_campaigns (id, listing_id, sale_price) VALUES ('c1', 'l1', 10)`); err != nil {
		t.Fatalf("insert campaign without seller_id: %v", err)
	}
	var seller string
	var cancelledAt *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT seller_id, cancelled_at FROM flash_sale_campaigns WHERE id = 'c1'`).Scan(&seller, &cancelledAt); err != nil {
		t.Fatalf("read campaign: %v", err)
	}
	if seller != "" || cancelledAt != nil {
		t.Fatalf("campaign = seller_id %q cancelled_at %v, want '' and NULL", seller, cancelledAt)
	}
}

func TestNewAdCampaignStartsAtZero(t *testing.T) {
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO ad_campaigns (id, listing_id) VALUES ('a1', 'l1')`); err != nil {
		t.Fatalf("insert ad campaign: %v", err)
	}
	var spent, impressions, clicks int64
	var category string
	if err := pool.QueryRow(t.Context(), `SELECT spent, impressions, clicks, category_id FROM ad_campaigns WHERE id = 'a1'`).Scan(&spent, &impressions, &clicks, &category); err != nil {
		t.Fatalf("read ad campaign: %v", err)
	}
	if spent != 0 || impressions != 0 || clicks != 0 || category != "" {
		t.Fatalf("ad campaign = spent %d impressions %d clicks %d category %q, want zeros and empty", spent, impressions, clicks, category)
	}
}

func TestNewUserUniqueIndex(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	insert := func(id, code, owner string, kind int) error {
		_, err := pool.Exec(ctx, `INSERT INTO vouchers (id, code, scope, discount_type, discount_value, quota, owner_user_id, kind)
			VALUES ($1, $2, 2, 2, 20000, 1, $3, $4)`, id, code, owner, kind)
		return err
	}
	pgCode := func(err error) string {
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			return pe.Code
		}
		return ""
	}

	if err := insert("n1", "NEWU1", "user-a", 2); err != nil {
		t.Fatalf("first new-user voucher: %v", err)
	}
	if err := insert("n2", "NEWU2", "user-a", 2); pgCode(err) != "23505" {
		t.Fatalf("second kind-2 voucher for the same owner: err=%v, want unique violation 23505", err)
	}
	if err := insert("n3", "NEWU3", "user-b", 2); err != nil {
		t.Fatalf("kind-2 voucher for another owner: %v", err)
	}
	if err := insert("n4", "NEWU4", "", 2); pgCode(err) != "23514" {
		t.Fatalf("kind-2 voucher without owner: err=%v, want check violation 23514", err)
	}
	if err := insert("s1", "STD1", "user-a", 1); err != nil {
		t.Fatalf("kind-1 voucher with the same owner must stay allowed by the partial index: %v", err)
	}
	if err := insert("s2", "STD2", "", 1); err != nil {
		t.Fatalf("public standard voucher: %v", err)
	}
	if err := insert("s3", "STD3", "", 1); err != nil {
		t.Fatalf("second public standard voucher: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM vouchers WHERE owner_user_id = 'user-a' AND kind = 2`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("kind-2 vouchers of user-a = %d err=%v, want 1", n, err)
	}
}

func TestReservationExpiresAtColumn(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC)
	vrepo := store.NewPostgresVoucherRepository(pool)
	rrepo := store.NewPostgresReservationRepository(pool)
	v, err := vrepo.Create(ctx, store.Voucher{Code: "EXP1", Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 10, PerUserLimit: 1, Active: true})
	if err != nil {
		t.Fatalf("voucher create: %v", err)
	}
	expires := now.Add(15 * time.Minute)
	if _, created, err := rrepo.Create(ctx, store.Reservation{ReservationID: "e1", VoucherID: v.ID, BuyerID: "b1", DiscountAmount: 10, Status: store.ReservationReserved, ExpiresAt: expires}); err != nil || !created {
		t.Fatalf("create hold: created=%v err=%v", created, err)
	}
	got, err := rrepo.GetByReservationID(ctx, "e1")
	if err != nil || !got.ExpiresAt.Equal(expires) {
		t.Fatalf("stored ExpiresAt = %v err=%v, want %v", got.ExpiresAt, err, expires)
	}

	count := func(at time.Time) int {
		t.Helper()
		n, err := rrepo.CountActiveByBuyer(ctx, v.ID, "b1", at)
		if err != nil {
			t.Fatalf("CountActiveByBuyer(%v): %v", at, err)
		}
		return n
	}
	if n := count(expires.Add(-time.Second)); n != 1 {
		t.Fatalf("count 1s before expiry = %d, want 1", n)
	}
	if n := count(expires); n != 0 {
		t.Fatalf("count at expiry = %d, want 0", n)
	}
	if n := count(expires.Add(time.Hour)); n != 0 {
		t.Fatalf("count after expiry = %d, want 0", n)
	}
	if err := rrepo.UpdateStatus(ctx, "e1", store.ReservationCommitted); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if n := count(expires.Add(24 * time.Hour)); n != 1 {
		t.Fatalf("committed hold past expires_at counts %d, want 1", n)
	}

	if _, _, err := rrepo.Create(ctx, store.Reservation{ReservationID: "e2", VoucherID: v.ID, BuyerID: "b1", DiscountAmount: 10, Status: store.ReservationReserved, ExpiresAt: expires}); err != nil {
		t.Fatalf("create second hold: %v", err)
	}
	if n := count(expires.Add(-time.Second)); n != 2 {
		t.Fatalf("committed plus live hold = %d, want 2", n)
	}
	if err := rrepo.UpdateStatus(ctx, "e2", store.ReservationReleased); err != nil {
		t.Fatalf("release: %v", err)
	}
	if n := count(expires.Add(-time.Second)); n != 1 {
		t.Fatalf("released hold must not count: got %d, want 1", n)
	}
	if n, err := rrepo.CountActiveByBuyer(ctx, v.ID, "someone-else", expires.Add(-time.Second)); err != nil || n != 0 {
		t.Fatalf("other buyer count = %d err=%v, want 0", n, err)
	}
}

func TestVoucherPerUserFieldsRoundTrip(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	vrepo := store.NewPostgresVoucherRepository(pool)
	if _, err := vrepo.Create(ctx, store.Voucher{Code: "PU3", Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 10, PerUserLimit: 3, NewUserOnly: true, Active: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := vrepo.GetByCode(ctx, "PU3")
	if err != nil {
		t.Fatalf("GetByCode: %v", err)
	}
	if got.PerUserLimit != 3 || !got.NewUserOnly || got.OwnerUserID != "" || got.Kind != store.VoucherKindStandard {
		t.Fatalf("round trip = per_user_limit %d new_user_only %v owner %q kind %d, want 3 true '' STANDARD", got.PerUserLimit, got.NewUserOnly, got.OwnerUserID, got.Kind)
	}
}

// Scenario: Creating a voucher or a campaign publishes nothing.
func TestCreatesWorkWithoutTheOutboxTable(t *testing.T) {
	pool := newTestPool(t)
	var tables int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'promotion_outbox'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("promotion_outbox tables = %d err=%v, want 0", tables, err)
	}
	if _, err := store.NewPostgresVoucherRepository(pool).Create(t.Context(), store.Voucher{Code: "NOBOX", Scope: 2}); err != nil {
		t.Fatalf("create voucher: %v", err)
	}
	campaigns := store.NewPostgresFlashSaleRepository(pool)
	if _, err := campaigns.Create(t.Context(), store.FlashSaleCampaign{ListingID: "l-1", SalePrice: 1, StockCap: 1}); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	if _, created, err := campaigns.CreateIdempotent(t.Context(), "admin-a", "no-outbox-key", "h", store.FlashSaleCampaign{ListingID: "l-2", SalePrice: 1, StockCap: 1}, time.Now()); err != nil || !created {
		t.Fatalf("create campaign with a key: created=%v err=%v", created, err)
	}
}

func TestThePlanTableHoldsNoSentence(t *testing.T) {
	pool := newTestPool(t)
	if got := columnsOf(t, pool, "subscription_plans"); slices.Contains(got, "features") {
		t.Errorf("subscription_plans columns = %v, want no features", got)
	}
	_, err := pool.Exec(t.Context(), `UPDATE subscription_plans SET features = '{x}' WHERE id = 'plan_pro'`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42703" {
		t.Fatalf("writing a sentence for a plan: err = %v, want SQLSTATE 42703", err)
	}
}
