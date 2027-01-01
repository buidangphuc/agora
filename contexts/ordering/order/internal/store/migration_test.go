package store_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func insertPlainOrder(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount) VALUES ($1, 'buyer', 'seller', 1000)`, id)
}

func indexDef(t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()
	var def string
	if err := pool.QueryRow(t.Context(), `SELECT COALESCE(max(indexdef), '') FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname = $1`, name).Scan(&def); err != nil {
		t.Fatalf("index %s: %v", name, err)
	}
	return def
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func latestMigration(t *testing.T, ups []string) int {
	t.Helper()
	number, _, _ := strings.Cut(filepath.Base(ups[len(ups)-1]), "_")
	latest, err := strconv.Atoi(number)
	if err != nil {
		t.Fatal(err)
	}
	return latest
}

// Scenario: All migrations apply and reverse
func TestMigrationsApplyAndReverse(t *testing.T) {
	migrationsDir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	ups, err := filepath.Glob(migrationsDir + "/*.up.sql")
	if err != nil || len(ups) == 0 {
		t.Fatalf("up migrations: %v (n=%d)", err, len(ups))
	}
	sort.Strings(ups)
	if err := migrate.Up(t.Context(), url, os.DirFS(migrationsDir)); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	var version int
	var dirty bool
	if err := pool.QueryRow(t.Context(), `SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if latest := latestMigration(t, ups); version != latest || dirty {
		t.Fatalf("schema version = %d dirty=%v, want %d clean", version, dirty, latest)
	}

	for i := len(ups) - 1; i >= 0; i-- {
		down := strings.TrimSuffix(ups[i], ".up.sql") + ".down.sql"
		b, err := os.ReadFile(down)
		if err != nil {
			t.Fatalf("read %s: %v", down, err)
		}
		mustExec(t, pool, string(b))
	}
	if n := countRows(t, pool, `SELECT count(*) FROM pg_class
		WHERE relnamespace = current_schema()::regnamespace AND relname NOT LIKE 'schema_migrations%'`); n != 0 {
		t.Fatalf("%d relations left after every down migration, want 0", n)
	}
}

func TestLifecycleSweepIndexesExist(t *testing.T) {
	pool := pgPool(t)
	for name, want := range map[string]string{
		"orders_payment_due_at_pending_idx":         "(payment_due_at) WHERE ((status = 1)",
		"orders_ship_by_unreminded_idx":             "(ship_by) WHERE ((status = ANY (ARRAY[1, 2]))",
		"orders_auto_complete_at_shipped_idx":       "(auto_complete_at) WHERE ((status = 3)",
		"order_returns_auto_approve_at_pending_idx": "(auto_approve_at) WHERE ((status = 1)",
		"order_returns_auto_refund_at_approved_idx": "(auto_refund_at) WHERE ((status = 2)",
		"orders_voucher_unsettled_idx":              "(updated_at, id) WHERE (voucher_settle_state <> 0)",
		"orders_flash_release_owed_idx":             "(updated_at, id) WHERE flash_release_owed",
		"orders_released_idx":                       "(returns_closed_at, id) WHERE (returns_closed_at IS NOT NULL)",
	} {
		if def := indexDef(t, pool, name); !strings.Contains(def, want) {
			t.Errorf("index %s = %q, want it to contain %q", name, def, want)
		}
	}
}

// Scenario (order-seller-list-paging): The seller list index exists.
func TestSellerListIndexExists(t *testing.T) {
	pool := pgPool(t)
	if def := indexDef(t, pool, "orders_seller_status_created_idx"); !strings.Contains(def, "(seller_id, status, created_at DESC, id DESC)") {
		t.Fatalf("orders_seller_status_created_idx = %q, want (seller_id, status, created_at DESC, id DESC)", def)
	}
}

func TestNewOrderAndSagaOweNothing(t *testing.T) {
	pool := pgPool(t)
	insertPlainOrder(t, pool, "o1")
	mustExec(t, pool, `INSERT INTO order_sagas (id, buyer_id) VALUES ('s1', 'b')`)

	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE voucher_settle_state = 0 AND NOT flash_release_owed`); n != 1 {
		t.Fatalf("orders that owe no voucher settlement and no flash release = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE flash_held IS NULL`); n != 1 {
		t.Fatalf("orders not known to hold flash stock = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_sagas WHERE voucher_holds = '{}' AND flash_holds = '{}'`); n != 1 {
		t.Fatalf("sagas with no recorded holds = %d, want 1", n)
	}
}

// Scenario (order-bundle-checkout): Rows written without bundle data are plain lines.
func TestBundleLinesDefaultToPlain(t *testing.T) {
	pool := pgPool(t)
	insertPlainOrder(t, pool, "o1")
	mustExec(t, pool, `INSERT INTO cart_items (id, user_id, listing_id, unit_price, title, seller_id) VALUES ('c1', 'u1', 'l1', 500, 't', 's1')`)
	mustExec(t, pool, `INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price, position, goods_value) VALUES ('i1', 'o1', 'l1', 't', 1, 500, 1, 500)`)
	for _, table := range []string{"cart_items", "order_items"} {
		if n := countRows(t, pool, `SELECT count(*) FROM `+table+` WHERE bundle_id = '' AND bundle_discount = 0`); n != 1 {
			t.Errorf("plain rows in %s = %d, want 1", table, n)
		}
	}
}

// Scenario (order-bundle-checkout): A bundle line stays separate from a plain line of the same listing.
func TestCartKeyAllowsPlainAndBundleLine(t *testing.T) {
	pool := pgPool(t)
	insert := func(id, bundle string) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO cart_items (id, user_id, listing_id, unit_price, title, seller_id, bundle_id)
			VALUES ($1, 'u1', 'l1', 500, 't', 's1', $2)`, id, bundle)
		return err
	}
	for i, bundle := range []string{"", "B1"} {
		if err := insert(fmt.Sprintf("c%d", i), bundle); err != nil {
			t.Fatalf("line with bundle %q: %v", bundle, err)
		}
	}
	if err := insert("dup", "B1"); err == nil {
		t.Fatal("duplicate (user, listing, variant, bundle) accepted")
	}
	if n := countRows(t, pool, `SELECT count(*) FROM cart_items WHERE user_id = 'u1'`); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}

// Scenario: The key covers the consumer and the event id
func TestProcessedEventsPrimaryKey(t *testing.T) {
	pool := pgPool(t)
	if def := indexDef(t, pool, "processed_events_pkey"); !strings.Contains(def, "UNIQUE") || !strings.Contains(def, "(consumer, event_id)") {
		t.Fatalf("processed_events_pkey = %q, want a unique key on (consumer, event_id)", def)
	}
}

func upTo(t *testing.T, dir, last string) fs.FS {
	t.Helper()
	files := fstest.MapFS{}
	all, err := filepath.Glob(dir + "/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		if name := filepath.Base(f); name[:4] <= last {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			files[name] = &fstest.MapFile{Data: data}
		}
	}
	return files
}

func TestTheParcelMigrationMarksOldOrdersAndReverses(t *testing.T) {
	dir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0009")); err != nil {
		t.Fatalf("migrate to 0009: %v", err)
	}
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, status, tracking_number, shipped_at, completed_at, updated_at) VALUES
		('road', 'b', 's', 100, 3, 'TYPED', '2026-01-01Z', NULL, '2026-01-09Z'),
		('done', 'b', 's', 100, 4, 'TYPED', NULL, '2026-01-02Z', '2026-01-09Z'),
		('new', 'b', 's', 100, 1, '', NULL, NULL, '2026-01-09Z')`)
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0010")); err != nil {
		t.Fatalf("migrate to 0010: %v", err)
	}
	for _, q := range []string{
		`id = 'road' AND delivered_at = '2026-01-01Z' AND tracking_number = ''`,
		`id = 'done' AND delivered_at = '2026-01-02Z' AND tracking_number = ''`,
		`id = 'new' AND delivered_at IS NULL`,
	} {
		if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE updated_at = '2026-01-09Z' AND `+q); n != 1 {
			t.Errorf("no order with %s", q)
		}
	}
	if indexDef(t, pool, "orders_tracking_number_key") == "" {
		t.Fatal("the tracking number is not unique")
	}
	mustExec(t, pool, `UPDATE orders SET tracking_number = 'CC1' WHERE id = 'road'`)
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET tracking_number = 'CC1' WHERE id = 'done'`); err == nil {
		t.Fatal("two orders carry one tracking number")
	}

	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value,
		shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
		VALUES ('cancel:road', 'road', 1, 'cancel', 'delivery', 'none', 0, 0, 0, 0, 0, 0, 0, true, 'nothing_to_send', now(), now())`)
	mustExec(t, pool, `INSERT INTO order_reservations (id, saga_id, order_id, listing_id, quantity, status, expires_at) VALUES ('res', 'sg', 'road', 'l', 1, 7, now())`)
	for i, reason := range []int{9, 10, 11, 12} {
		mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, status, cancel_reason) VALUES ($1, 'b', 's', 100, 5, $2)`, fmt.Sprintf("c%d", i), reason)
	}
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status) VALUES ('ret', 'done', 'b', 's', '', 1, 1, 7)`)

	down, err := os.ReadFile(filepath.Join(dir, "0010_parcel.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(down))
	for q, want := range map[string]int{
		`SELECT count(*) FROM order_undos WHERE actor = 'system'`:                                                                                          1,
		`SELECT count(*) FROM order_reservations WHERE status = 4`:                                                                                         1,
		`SELECT count(*) FROM orders WHERE cancel_reason = 5`:                                                                                              4,
		`SELECT count(*) FROM order_returns WHERE status = 3`:                                                                                              1,
		`SELECT count(*) FROM pg_indexes WHERE indexname = 'orders_tracking_number_key' AND schemaname = current_schema()`:                                 0,
		`SELECT count(*) FROM information_schema.columns WHERE table_name = 'orders' AND column_name = 'delivered_at' AND table_schema = current_schema()`: 0,
	} {
		if n := countRows(t, pool, q); n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
	up, err := os.ReadFile(filepath.Join(dir, "0010_parcel.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(up))
}

func TestTheUndoMigrationFillsWhatWasPaidAndReverses(t *testing.T) {
	migrationsDir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	if err := migrate.Up(t.Context(), url, upTo(t, migrationsDir, "0005")); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, xu_amount, shipping_fee) VALUES ('o', 'b', 's', 900, 100, 30)`)
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, status) VALUES ('r', 'o', 'b', 's', '', 50, 4)`)
	if err := migrate.Up(t.Context(), url, upTo(t, migrationsDir, "0006")); err != nil {
		t.Fatalf("migrate to 0006: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE goods_paid = 970 AND shipping_paid = 30`); n != 1 {
		t.Fatal("what was paid is not filled")
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_returns WHERE status = 6 AND goods_amount = 50`); n != 1 {
		t.Fatal("the old return is not decided")
	}
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET undone_goods = 971`); err == nil {
		t.Fatal("more than was paid can be undone")
	}
	down, err := os.ReadFile(filepath.Join(migrationsDir, "0006_order_undos.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(down))
	if n := countRows(t, pool, `SELECT count(*) FROM order_returns WHERE status = 5 AND NOT xu_return_owed`); n != 1 {
		t.Fatal("the return of a cash order is not settled outside again")
	}
}

func TestTheGoodwillMigrationChecksItsRowsAndReverses(t *testing.T) {
	url := testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	dir := testkit.UnitMigrations(t)
	if err := migrate.Up(t.Context(), url, os.DirFS(dir)); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	insertPlainOrder(t, pool, "o1")
	insert := func(id, note, channel, state string) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value,
			shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, note)
			VALUES ($1, 'o1', 1, 'goodwill', 'seller', $3, 0, 1, 1, 0, 1, 0, 0, false, $4, now(), now(), $2)`, id, note, channel, state)
		return err
	}
	for name, err := range map[string]error{
		"no note":               insert("rpc:a", "", "provider", "to_send"),
		"no refund id":          insert("rpc:", "late", "provider", "to_send"),
		"cash without a claim":  insert("rpc:a", "late", "seller_cash", "seller_owes"),
		"never collected money": insert("rpc:a", "late", "none", "not_collected"),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := insert("rpc:a", "late", "provider", "to_send"); err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile(filepath.Join(dir, "0008_goodwill_refunds.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(down))
	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE direct_refunded_amount = 0 AND NOT xu_release_owed`); n != 1 {
		t.Fatal("the direct refunds of an order are not back")
	}
}

func TestUndoAnswersHaveTheirIndexesAndStates(t *testing.T) {
	pool := pgPool(t)
	for _, name := range []string{
		"order_undos_next_ask_idx", "order_undos_unbooked_idx", "order_undos_transfer_open_idx",
		"order_undos_updated_idx", "orders_cancelled_unreleased_idx",
	} {
		if indexDef(t, pool, name) == "" {
			t.Errorf("index %s is missing", name)
		}
	}
	insertPlainOrder(t, pool, "o-1")
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
		money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
		VALUES ('cancel:o-1', 'o-1', 1, 'cancel', 'buyer', 'provider', 0, 1000, 1000, 0, 1000, 0, 0, true, 'to_send', now(), now())`)
	for _, sql := range []string{
		`UPDATE order_undos SET booking_state = 'refused'`,
		`UPDATE order_undos SET booking_state = 'booked', answer_code = 'above_payment'`,
		`UPDATE order_undos SET money_state = 'seller_owes'`,
	} {
		if _, err := pool.Exec(t.Context(), sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}
	for _, state := range []string{"on_the_way", "paid", "stuck", "paid_by_hand"} {
		mustExec(t, pool, `UPDATE order_undos SET money_state = $1`, state)
	}
}

const shipmentSchema = `SELECT COALESCE(string_agg(line, E'\n' ORDER BY line), '') FROM (
	SELECT concat_ws(' ', 'table', c.relname, c.relowner::regrole, c.relacl::text) AS line FROM pg_class c
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relname IN ('shipments', 'shipment_checkpoints')
	UNION ALL SELECT concat_ws(' ', 'column', table_name, ordinal_position, column_name, data_type, is_nullable, column_default)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name IN ('shipments', 'shipment_checkpoints')
	UNION ALL SELECT concat_ws(' ', 'constraint', c.relname, k.conname, pg_get_constraintdef(k.oid)) FROM pg_constraint k
		JOIN pg_class c ON c.oid = k.conrelid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relname IN ('shipments', 'shipment_checkpoints')
	UNION ALL SELECT concat_ws(' ', 'index', indexname, indexdef) FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename IN ('shipments', 'shipment_checkpoints')
) lines`

func TestTheShipmentTablesGoAndComeBack(t *testing.T) {
	dir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	schema := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(t.Context(), shipmentSchema).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	run := func(file string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, pool, string(data))
	}
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0011")); err != nil {
		t.Fatalf("migrate to 0011: %v", err)
	}
	before := schema()
	if before == "" {
		t.Fatal("0011 has no shipment tables")
	}
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0012")); err != nil {
		t.Fatalf("migrate to 0012: %v", err)
	}
	if left := schema(); left != "" {
		t.Fatalf("after up:\n%s", left)
	}
	run("0012_drop_shipments.down.sql")
	if after := schema(); after != before {
		t.Fatalf("after down:\n%s\nwant:\n%s", after, before)
	}
	run("0012_drop_shipments.up.sql")
	if left := schema(); left != "" {
		t.Fatalf("after up again:\n%s", left)
	}
}

func TestTheDisputeMigrationChecksItsRowsAndReverses(t *testing.T) {
	dir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0014")); err != nil {
		t.Fatalf("migrate to 0014: %v", err)
	}
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount) VALUES ('o', 'b', 's', 100)`)
	for _, id := range []string{"r1", "r2", "r3"} {
		mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, kind, dispute_again_until)
			VALUES ($1, 'o', 'b', 's', '', 10, 10, 3, 'refund_only', now())`, id)
	}
	hold := `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, closed_at, close_reason, close_note,
		dispute_until, award_goods, award_shipping) VALUES ($1, $2, 'o', now(), now(), %s, %s)`
	for i, row := range []struct{ ret, closed, rest string }{
		{"r1", "NULL", "'', '', NULL, 0, 0"},
		{"r2", "now()", "'closed_by_staff', 'n', now(), 1, 1"},
		{"r2", "now()", "'dispute_rejected', '', now(), 0, 0"},
		{"r2", "now()", "'ruled_for_buyer', '', NULL, 0, 0"},
		{"r2", "now()", "'ruled_for_seller', '', NULL, 0, 0"},
		{"r2", "now()", "'cash_confirmed', '', NULL, 0, 0"},
	} {
		if _, err := pool.Exec(t.Context(), fmt.Sprintf(hold, row.closed, row.rest), fmt.Sprintf("ok%d", i), row.ret); err != nil {
			t.Errorf("%s %s was refused: %v", row.closed, row.rest, err)
		}
	}
	for i, row := range []struct{ ret, closed, rest, constraint string }{
		{"r1", "NULL", "'', '', NULL, 0, 0", "order_dispute_holds_open_key"},
		{"r3", "now()", "'', '', NULL, 0, 0", "order_dispute_holds_close_check"},
		{"r3", "NULL", "'ruled_for_seller', '', NULL, 0, 0", "order_dispute_holds_close_check"},
		{"r3", "now()", "'forgotten', '', NULL, 0, 0", "order_dispute_holds_reason_check"},
		{"r3", "now()", "'ruled_for_buyer', 'n', NULL, 0, 0", "order_dispute_holds_staff_check"},
		{"r3", "now()", "'closed_by_staff', '', NULL, 0, 0", "order_dispute_holds_staff_check"},
		{"r3", "now()", "'ruled_for_seller', '', now(), 0, 0", "order_dispute_holds_staff_check"},
		{"r3", "NULL", "'', '', now(), 0, 0", "order_dispute_holds_staff_check"},
		{"r3", "NULL", "'', '', NULL, -1, 0", "order_dispute_holds_award_goods_check"},
		{"r3", "NULL", "'', '', NULL, 0, -1", "order_dispute_holds_award_shipping_check"},
	} {
		_, err := pool.Exec(t.Context(), fmt.Sprintf(hold, row.closed, row.rest), fmt.Sprintf("bad%d", i), row.ret)
		if err == nil || !strings.Contains(err.Error(), row.constraint) {
			t.Errorf("%s %s: %v, want %s", row.closed, row.rest, err, row.constraint)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
		AND indexname IN ('order_dispute_holds_open_key', 'order_dispute_holds_order_idx', 'order_dispute_holds_queue_idx')`); n != 3 {
		t.Errorf("indexes of the holds = %d, want 3", n)
	}
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value,
		shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at) VALUES
		('return:r1', 'o', 1, 'return', 'r1', 'seller', 'provider', 0, 10, 10, 0, 10, 0, 0, false, 'to_send', now(), now())`)
	if n := countRows(t, pool, `SELECT count(*) FROM order_undos WHERE awarded_value = 0 AND ruled_at IS NULL`); n != 1 {
		t.Error("an undo starts without an award")
	}
	if _, err := pool.Exec(t.Context(), `UPDATE order_undos SET awarded_value = -1`); err == nil || !strings.Contains(err.Error(), "order_undos_awarded_check") {
		t.Errorf("a negative award: %v", err)
	}

	added := `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
		AND (table_name = 'order_dispute_holds' OR (table_name, column_name) IN
		(('order_returns', 'dispute_again_until'), ('order_undos', 'awarded_value'), ('order_undos', 'ruled_at')))`
	for _, file := range []string{"0014_dispute_holds.down.sql", "0014_dispute_holds.up.sql"} {
		sql, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, pool, string(sql))
		if n := countRows(t, pool, added); (n == 0) != strings.Contains(file, ".down.") {
			t.Fatalf("columns after %s = %d", file, n)
		}
	}
}
