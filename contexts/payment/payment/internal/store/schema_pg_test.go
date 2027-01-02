package store_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func wantCode(t *testing.T, pool *pgxpool.Pool, code, what, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql, args...)
	if got := pgCode(err); got != code {
		t.Fatalf("%s: want SQLSTATE %s, got %v", what, code, err)
	}
}

func scalar[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("scalar %q: %v", sql, err)
	}
	return v
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestMigrationsApplyUpDownUp(t *testing.T) {
	files := func(pattern string) []string {
		names, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("migrations %s = %v, %v", pattern, names, err)
		}
		return names
	}
	ups, downs := files("*.up.sql"), files("*.down.sql")
	slices.Reverse(downs)
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	tables := func() int {
		return scalar[int](t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'schema_migrations'`)
	}
	queueIndexes := func() int {
		return scalar[int](t, pool, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
			AND tablename = 'payout_requests' AND indexdef LIKE '%(status, created_at, id)'`)
	}
	want := tables()
	if want != 24 || queueIndexes() != 1 {
		t.Fatalf("after up: tables = %d queue indexes = %d, want 24 and 1", want, queueIndexes())
	}
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	if got := tables(); got != 0 {
		t.Fatalf("tables after down = %d, want 0", got)
	}
	for _, name := range ups {
		mustExec(t, pool, migrationSQL(t, name))
	}
	if got := tables(); got != want || queueIndexes() != 1 {
		t.Fatalf("after the second up: tables = %d queue indexes = %d, want %d and 1", got, queueIndexes(), want)
	}
}

func TestTheOlderBooksAreGone(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	files, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), "*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations = %v, %v", files, err)
	}
	downs, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), "*.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(downs)
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	for _, name := range files {
		if name == "0010_old_books.up.sql" {
			mustExec(t, pool, `INSERT INTO seller_wallets (id, seller_id, balance) VALUES ('w', 's', 5)`)
			mustExec(t, pool, `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id) VALUES ('l', 's', 'ORDER_SETTLEMENT', 5, 'COMPLETED', 'p')`)
			mustExec(t, pool, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, ledger_entry_id) VALUES ('p', 's', 5, 'VCB', '1', 'A', 'l')`)
			for _, rule := range []string{"return_refund", "refund_entry", "cod_share"} {
				mustExec(t, pool, `INSERT INTO reconciliation_items (rule, subject_id, ours, theirs, first_seen, last_seen) VALUES ($1, 'x', 'a', 'b', now(), now())`, rule)
			}
		}
		mustExec(t, pool, migrationSQL(t, name))
	}
	gone := []string{"payment_refunds", "cod_share_reversals", "wallet_ledger", "seller_wallets", "wallet_transactions"}
	if n := scalar[int](t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = ANY($1)`, gone); n != 0 {
		t.Errorf("older tables left = %d, want 0", n)
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name = 'payout_requests' AND column_name = 'ledger_entry_id'`); n != 0 {
		t.Errorf("payout_requests still has ledger_entry_id")
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM payout_requests WHERE id = 'p'`); n != 1 {
		t.Errorf("payout rows = %d, want 1", n)
	}
	closed := scalar[string](t, pool, `SELECT string_agg(rule, ',' ORDER BY rule) FROM reconciliation_items WHERE resolved_at IS NOT NULL`)
	if closed != "refund_entry,return_refund" {
		t.Errorf("closed items = %q, want those of the rules that went", closed)
	}
}

func columnsOf(t *testing.T, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var cols string
	if err := pool.QueryRow(context.Background(), `SELECT string_agg(concat_ws(' ', column_name, data_type, is_nullable, replace(column_default, $1, 'outbox')), E'\n' ORDER BY column_name)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1`, table).Scan(&cols); err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return cols
}

func TestOutboxTableMatchesSDKSchema(t *testing.T) {
	const reference = "sdk_reference_events"
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	ddl, err := outbox.SchemaSQL(reference)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, ddl)
	if got, want := columnsOf(t, pool, outboxTable), columnsOf(t, pool, reference); got != want {
		t.Errorf("outbox columns differ from the SDK schema:\n got %s\nwant %s", got, want)
	}
	for _, suffix := range []string{"_status_idx", "_agg_idx", "_pending_idx"} {
		const q = `SELECT coalesce(max(replace(indexdef, $1, 'outbox')), '') FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1 || $2`
		var got, want string
		if err := pool.QueryRow(context.Background(), q, outboxTable, suffix).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(context.Background(), q, reference, suffix).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got != want || got == "" {
			t.Errorf("index %s = %q, want %q", suffix, got, want)
		}
	}
}

func TestStoreKeepsRefundStatusAndAmountRules(t *testing.T) {
	pool := migratedPool(t)
	const insertPayment = `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status, refunded_amount) VALUES ($1, $1, 'b', 500, $2, $3)`
	mustExec(t, pool, insertPayment, "tx-paid", 2, 0)
	wantCode(t, pool, "23514", "REFUNDED with a partial amount", insertPayment, "n1", 4, 200)
	wantCode(t, pool, "23514", "PARTIALLY_REFUNDED with refunded 0", insertPayment, "n2", 5, 0)
	wantCode(t, pool, "23514", "PARTIALLY_REFUNDED with refunded = amount", insertPayment, "n3", 5, 500)
	wantCode(t, pool, "23514", "a PAID payment moved to REFUNDED partially", `UPDATE payment_transactions SET status = 4, refunded_amount = 50 WHERE id = 'tx-paid'`)
	wantCode(t, pool, "23514", "refunded_amount above amount", `UPDATE payment_transactions SET refunded_amount = 501 WHERE id = 'tx-paid'`)
	wantCode(t, pool, "23514", "negative refunded_amount", `UPDATE payment_transactions SET refunded_amount = -1 WHERE id = 'tx-paid'`)
	wantCode(t, pool, "23514", "negative xu_amount", `UPDATE payment_transactions SET xu_amount = -1 WHERE id = 'tx-paid'`)
	mustExec(t, pool, insertPayment, "n4", 4, 500)
}

func insertTx(pool *pgxpool.Pool, id, orderID string, status int) error {
	refunded := map[int]int{4: 1000, 5: 500}[status]
	_, err := pool.Exec(context.Background(), `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status, refunded_amount) VALUES ($1, $2, 'b', 1000, $3, $4)`, id, orderID, status, refunded)
	return err
}

func TestStoreRefusesSecondOpenTransactionForOneOrder(t *testing.T) {
	pool := migratedPool(t)
	if err := insertTx(pool, "first", "o-1", 1); err != nil {
		t.Fatalf("first transaction refused: %v", err)
	}
	for _, status := range []int{1, 2, 3, 4, 5} {
		err := insertTx(pool, fmt.Sprintf("dup-%d", status), "o-1", status)
		if got := pgCode(err); got != "23505" {
			t.Fatalf("second open transaction with status %d: want SQLSTATE 23505, got %v", status, err)
		}
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM payment_transactions WHERE order_id = 'o-1'`); n != 1 {
		t.Fatalf("order o-1 holds %d transactions, want 1", n)
	}
}

func TestStoreCancelledTransactionDoesNotBlockANewOne(t *testing.T) {
	pool := migratedPool(t)
	if err := insertTx(pool, "cancelled-1", "o-2", 6); err != nil {
		t.Fatalf("cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "cancelled-2", "o-2", 6); err != nil {
		t.Fatalf("second cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "open", "o-2", 1); err != nil {
		t.Fatalf("new transaction blocked by a cancelled one: %v", err)
	}
}

func TestStorePayoutKeyIsUniquePerSeller(t *testing.T) {
	pool := migratedPool(t)
	insert := func(id, seller string, key any) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, idempotency_key)
			VALUES ($1, $2, 1, 'VCB', '100001', 'A', 1, $3)`, id, seller, key)
		return err
	}
	if err := insert("a", "sa", "k"); err != nil {
		t.Fatal(err)
	}
	if got := pgCode(insert("dup", "sa", "k")); got != "23505" {
		t.Fatalf("same seller and key: want 23505, got %q", got)
	}
	if err := insert("b", "sb", "k"); err != nil {
		t.Fatalf("same key for another seller refused: %v", err)
	}
	for _, id := range []string{"n1", "n2"} {
		if err := insert(id, "sa", nil); err != nil {
			t.Fatalf("row %s without a key refused: %v", id, err)
		}
	}
}

func TestTheBooksRefuseRowsThatCannotBe(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `WITH b AS (INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ('b', 'sale', 's', 'o', 'o'))
		INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('b', 'seller', 's', 'o', 1), ('b', 'bank', '', 'o', -1)`)
	const entry = `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('b', $1, $2, 'o', $3)`
	const batch = `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ($1, $2, 's', $3, 'r')`
	wantCode(t, pool, "23514", "an entry of 0", entry, "fee", "", int64(0))
	wantCode(t, pool, "23514", "a seller without an owner", entry, "seller", "", int64(1))
	wantCode(t, pool, "23514", "a commission with an owner", entry, "commission", "s", int64(1))
	wantCode(t, pool, "23514", "an unknown account", entry, "other", "", int64(1))
	wantCode(t, pool, "23514", "an unknown kind", batch, "k", "bonus", "o")
	wantCode(t, pool, "23514", "a sale without an order", batch, "n", "sale", "")
	wantCode(t, pool, "23514", "a payout with an order", batch, "p", "payout", "o")
	wantCode(t, pool, "23514", "a repayment with an order", batch, "r", "repayment", "o")
	wantCode(t, pool, "23514", "a write-off with an order", batch, "w", "write_off", "o")
	mustExec(t, pool, batch, "a1", "adjustment", "o")
	mustExec(t, pool, batch, "a2", "adjustment", "")
}

func TestARefundPaidByHandNamesItsTransfer(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', 'txn', 'a', 100, now(), now())`)
	const insert = `INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, next_try_at, paid_by_hand, bank_reference, by_hand_reason)
		VALUES ($1, 'mock', 'txn', 1, now(), $2, $3, CASE WHEN $2 THEN 'account_closed' ELSE '' END)`
	wantCode(t, pool, "23514", "by hand without a reference", insert, "bad", true, "")
	mustExec(t, pool, insert, "by-hand", true, "FT1")
	mustExec(t, pool, insert, "sent", false, "")
}

func TestTheTablesOfTheSellersMoneyRefuseRowsThatCannotBe(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ('b', 'sale', 's', 'o', 'o'), ('c', 'sale', 's', 'p', 'p')`)
	const debt = `INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, peak_amount, opened_at) VALUES ($1, 's', 'refund', 'b', 1, now())`
	mustExec(t, pool, debt, "d")
	wantCode(t, pool, "23505", "a second open debt of a seller", debt, "e")
	const insert = `INSERT INTO wallet_adjustments (id, idempotency_key, seller_id, amount, reason, corrects_batch_id,
		reconciliation_rule, reconciliation_subject, debt_id, requested_by, approved_by) VALUES ($1, $1, 's', $2, $3, $4, $5, $6, $7, 'fp', $8)`
	var none *string
	word := func(s string) *string { return &s }
	row := func(id string, amount int64, reason string, batch, rule, subject, debtID *string, approver string) []any {
		return []any{id, amount, reason, batch, rule, subject, debtID, approver}
	}
	refused := func(code, what string, args []any) { t.Helper(); wantCode(t, pool, code, what, insert, args...) }
	refused("23514", "a correction of 0", row("1", 0, "wrong_booking", word("b"), none, none, none, ""))
	refused("23514", "two targets", row("2", 1, "wrong_booking", word("b"), word("undo_batch"), word("o/u"), none, ""))
	refused("23514", "no target", row("3", 1, "wrong_booking", none, none, none, none, ""))
	refused("23514", "a write-off without a debt", row("4", 1, "debt_written_off", none, none, none, none, ""))
	refused("23514", "a repayment with a target", row("5", 1, "debt_repaid", word("b"), none, none, none, ""))
	refused("23514", "a repayment of -100", row("6", -100, "debt_repaid", none, none, none, none, ""))
	mustExec(t, pool, insert, row("7", 1, "wrong_booking", word("b"), none, none, none, "")...)
	refused("23505", "a second correction of one batch", row("8", 2, "wrong_booking", word("b"), none, none, none, ""))
	refused("23514", "two persons who are one", row("9", 1, "wrong_booking", word("c"), none, none, none, "fp"))
	mustExec(t, pool, insert, row("with-debt", 100, "debt_repaid", none, none, none, word("d"), "")...)
	mustExec(t, pool, insert, row("without-debt", 100, "debt_repaid", none, none, none, none, "")...)
}

func TestTheMigrationOpensTheDebtsFromBefore(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	files := func(pattern string) []string {
		names, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("migrations %s = %v, %v", pattern, names, err)
		}
		return names
	}
	downs := files("*.down.sql")
	slices.Reverse(downs)
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	for _, name := range files("*.up.sql") {
		if name == "0012_seller_money.up.sql" {
			for _, b := range []struct {
				id, seller, order string
				amount            int64
			}{{"old", "low", "o1", -2000}, {"new", "low", "o2", -3000}, {"high", "high", "o3", 5000}} {
				mustExec(t, pool, `WITH b AS (INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ($1, 'undo', $2, $3, $1))
					INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
					VALUES ($1, 'seller', $2, $3, $4::bigint), ($1, 'buyer_money', '', $3, -$4::bigint)`, b.id, b.seller, b.order, b.amount)
			}
		}
		mustExec(t, pool, migrationSQL(t, name))
	}
	got := scalar[string](t, pool, `SELECT COALESCE(string_agg(concat_ws(' ', seller_id, cause, cause_batch_id, order_id, peak_amount, closed_at IS NULL), ','), '')
		FROM seller_debts`)
	const want = "low refund new o2 5000 t"
	if got != want {
		t.Errorf("debts = %q, want %q", got, want)
	}
	debts := func() string {
		return scalar[string](t, pool, `SELECT COALESCE(string_agg(concat_ws(' ', seller_id, cause, cause_batch_id, order_id, peak_amount, closed_at IS NULL), ','), '')
			FROM seller_debts`)
	}
	down := migrationSQL(t, "0012_seller_money.down.sql")
	mustExec(t, pool, down)
	mustExec(t, pool, migrationSQL(t, "0012_seller_money.up.sql"))
	if got := debts(); got != want {
		t.Errorf("debts after down and up = %q, want %q", got, want)
	}
	mustExec(t, pool, `WITH b AS (INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ('adj', 'adjustment', 'high', '', 'adj'))
		INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('adj', 'seller', 'high', '', 1), ('adj', 'adjustment', '', '', -1)`)
	wantCode(t, pool, "23514", "down with a batch of a new kind", down)
	if got := debts(); got != want {
		t.Errorf("debts after the refused down = %q, want %q", got, want)
	}
}

func TestThePayoutsOfBeforeKeepTheirFacts(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	files := func(pattern string) []string {
		names, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("migrations %s = %v, %v", pattern, names, err)
		}
		return names
	}
	downs := files("*.down.sql")
	slices.Reverse(downs)
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	for _, name := range files("*.up.sql") {
		if name < "0013" {
			mustExec(t, pool, migrationSQL(t, name))
		}
	}
	mustExec(t, pool, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, created_at, resolved_at, resolution_reason) VALUES
		('pending', 's', 1, 'VCB', '0123', 'A', 1, '2026-01-01Z', NULL, NULL),
		('paid', 's', 1, 'VCB', '0123', 'A', 3, '2026-01-01Z', '2026-01-02Z', 'sent'),
		('paid-untimed', 's', 1, 'VCB', '0123', 'A', 3, '2026-01-03Z', NULL, NULL),
		('refused', 's', 1, 'VCB', '0123', 'A', 4, '2026-01-01Z', '2026-01-02Z', 'wrong number'),
		('gone', 'erased', 1, 'VCB', 'Đã xóa', 'Đã xóa', 3, '2026-01-01Z', '2026-01-02Z', NULL),
		('gone-late', 'erased', 1, 'VCB', '0123', 'A', 1, '2026-01-04Z', NULL, NULL)`)
	facts := func() string {
		return scalar[string](t, pool, `SELECT string_agg(concat_ws(' ', id, account_number, account_name, reject_reason,
			transfer_code ~ '^AGR[0-9A-HJKMNP-TV-Z]{12}$', to_char(approved_at AT TIME ZONE 'UTC', 'MM-DD'), to_char(paid_at AT TIME ZONE 'UTC', 'MM-DD')), '; ' ORDER BY id)
			FROM payout_requests`)
	}
	up := migrationSQL(t, "0013_payout_states.up.sql")
	mustExec(t, pool, up)
	const want = "gone    t 01-02 01-02; gone-late    f; paid 0123 A  t 01-02 01-02; paid-untimed 0123 A  t 01-03 01-03; pending 0123 A  f; refused 0123 A other f"
	if got := facts(); got != want {
		t.Errorf("after up = %q, want %q", got, want)
	}
	if got := scalar[string](t, pool, `SELECT string_agg(user_id, ',') FROM erased_accounts`); got != "erased" {
		t.Errorf("erased accounts = %q", got)
	}
	kept := func() string {
		return scalar[string](t, pool, `SELECT string_agg(concat_ws(' ', id, transfer_code, reject_reason, approved_at, paid_at), '; ' ORDER BY id) FROM payout_requests`)
	}
	before := kept()
	mustExec(t, pool, migrationSQL(t, "0013_payout_states.down.sql"))
	if got := scalar[int](t, pool, `SELECT count(*) FROM payout_requests WHERE account_number = 'Đã xóa' AND account_name = 'Đã xóa' AND resolution_reason IS NULL`); got != 2 {
		t.Errorf("rows of the erased account after down = %d, want 2", got)
	}
	mustExec(t, pool, up)
	if got := kept(); got != before {
		t.Errorf("facts after down and up = %q, want %q", got, before)
	}
}

func TestAPayoutRowHoldsItsFacts(t *testing.T) {
	pool := migratedPool(t)
	const insert = `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status,
		transfer_code, approved_at, paid_at, failure, reject_reason, unclaimed)
		VALUES ($1, 's', $2, 'VCB', '100001', 'A', $3, $4, CASE WHEN $5 THEN now() END, CASE WHEN $6 THEN now() END, $7, $8, $9)`
	type row struct {
		amount, status  int
		code            string
		approved, paid  bool
		failure, reject string
		unclaimed       bool
	}
	const code = "AGR0123456789AB"
	n := 0
	args := func(r row) []any {
		n++
		return []any{fmt.Sprint(n), r.amount, r.status, r.code, r.approved, r.paid, r.failure, r.reject, r.unclaimed}
	}
	for what, r := range map[string]row{
		"an amount of 0":                {0, 1, "", false, false, "", "", false},
		"an unknown status":             {1, 5, "", false, false, "", "", false},
		"processing without a code":     {1, 2, "", true, false, "", "", false},
		"pending with a code":           {1, 1, code, false, false, "", "", false},
		"a code of another form":        {1, 2, "AGR0123456789IL", true, false, "", "", false},
		"completed without paid_at":     {1, 3, code, true, false, "", "", false},
		"processing without approval":   {1, 2, code, false, false, "", "", false},
		"rejected with an approval":     {1, 4, "", true, false, "", "other", false},
		"a failure without its status":  {1, 2, code, true, false, "not_sent", "", false},
		"failed without a failure":      {1, 20, code, true, false, "", "", false},
		"a reason without its status":   {1, 1, "", false, false, "", "other", false},
		"rejected without a reason":     {1, 4, "", false, false, "", "", false},
		"unclaimed and did not go back": {1, 1, "", false, false, "", "", true},
	} {
		wantCode(t, pool, "23514", what, insert, args(r)...)
	}
	mustExec(t, pool, insert, args(row{1, 20, code, true, false, "not_sent", "", true})...)
	wantCode(t, pool, "23505", "a code twice", insert, args(row{1, 2, code, true, false, "", "", false})...)
}
