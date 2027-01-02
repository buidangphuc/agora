package store_test

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

var quoted = regexp.MustCompile(`'([^']*)'`)

func checkList(t *testing.T, pool *pgxpool.Pool, constraint string) []string {
	t.Helper()
	def := scalar[string](t, pool, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, constraint)
	var words []string
	for _, m := range quoted.FindAllStringSubmatch(def, -1) {
		words = append(words, m[1])
	}
	slices.Sort(words)
	return words
}

type contractEnum interface {
	enumtext.Enum
}

func enumWords[E contractEnum](zero E) []string {
	var words []string
	values := zero.Descriptor().Values()
	for i := range values.Len() {
		if word := enumtext.Of(E(values.Get(i).Number())); word != "" {
			words = append(words, word)
		}
	}
	return words
}

func TestTheCodeListsOfTheTablesAreTheListsOfTheCode(t *testing.T) {
	pool := migratedPool(t)
	byHand := enumWords(paymentv1.RefundByHandReason(0))
	for constraint, want := range map[string][]string{
		"payout_requests_bank_code_check":       payment.PayoutBankCodes(),
		"reconciliation_items_rule_check":       reconcile.Rules,
		"reconciliation_amounts_rule_check":     reconcile.Rules,
		"wallet_adjustments_rule_check":         reconcile.Rules,
		"wallet_adjustment_items_rule_check":    reconcile.Rules,
		"payout_requests_failure_words_check":   append(enumWords(paymentv1.PayoutFailure(0)), ""),
		"payout_requests_reject_words_check":    append(enumWords(paymentv1.PayoutRejectReason(0)), ""),
		"payment_account_status_status_check":   enumWords(identityv1.UserStatus(0)),
		"provider_refunds_by_hand_reason_check": append(slices.Clone(byHand), ""),
		"payment_transactions_currency_check":   {"VND"},
		"payment_attempts_currency_check":       {"VND"},
		"provider_receipts_provider_check":      {payment.MockProviderName},
		"payment_attempts_provider_check":       {payment.MockProviderName},
		"provider_refunds_provider_check":       {payment.MockProviderName},
		"unmatched_money_provider_check":        {payment.MockProviderName},
	} {
		want = slices.Clone(want)
		slices.Sort(want)
		if got := checkList(t, pool, constraint); !slices.Equal(got, want) {
			t.Errorf("%s allows %q, want %q", constraint, got, want)
		}
	}
}

func TestTheTablesRefuseAnotherSpellingOfTheAccountAndTheReference(t *testing.T) {
	pool := migratedPool(t)
	const payout = `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name) VALUES ($1, 's', 1, $2, $3, $4)`
	for id, row := range map[string][3]string{
		"letters":   {"VCB", "12345a", "AN"},
		"short":     {"VCB", "12345", "AN"},
		"lower":     {"VCB", "123456", "An"},
		"accent":    {"VCB", "123456", "ĐÀO"},
		"doubled":   {"VCB", "123456", "AN  AN"},
		"padded":    {"VCB", "123456", "AN "},
		"half":      {"VCB", "123456", ""},
		"otherbank": {"XXX", "123456", "AN"},
	} {
		wantCode(t, pool, "23514", id, payout, id, row[0], row[1], row[2])
	}
	mustExec(t, pool, payout, "good", "VCB", "123456", "AN AN")
	mustExec(t, pool, payout, "erased", "VCB", "", "")

	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', 'txn', 'a', 100, now(), now())`)
	const refund = `INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, next_try_at, paid_by_hand, bank_reference, by_hand_reason, note)
		VALUES ($1, 'mock', 'txn', 1, now(), true, $2, $3, $4)`
	wantCode(t, pool, "23514", "by hand without a reason", refund, "r0", "FT0", "", "")
	wantCode(t, pool, "23514", "other without a note", refund, "r0", "FT0", "other", "")
	mustExec(t, pool, refund, "r1", "FT1", "account_closed", "")
	wantCode(t, pool, "23514", "a separator", refund, "r2", "FT-2", "other", "why")
	wantCode(t, pool, "23514", "a lower case", refund, "r2", "ft2", "other", "why")
	wantCode(t, pool, "23505", "a used reference", refund, "r2", "FT1", "other", "why")
}

func TestTheMigrationCleansTheRowsFromBeforeTheChecks(t *testing.T) {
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
		if name < "0015" {
			mustExec(t, pool, migrationSQL(t, name))
		}
	}
	mustExec(t, pool, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name) VALUES
		('a', 's', 1, 'VCB', ' 0123-456 789 ', '  Đặng thị   Đào '),
		('b', 's', 1, 'ZZZ', '12', 'x'),
		('d', 's', 1, 'AGRIBANK', '0123456789', 'AN'),
		('e', 's', 1, 'VCB', 'AB0123456789', 'AN'),
		('c', 's', 1, 'VCB', '', '')`)
	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', 'txn', 'a', 100, now(), now())`)
	mustExec(t, pool, `INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, next_try_at, paid_by_hand, bank_reference, note, created_at) VALUES
		('r1', 'mock', 'txn', 1, now(), true, 'ft 1', 'n', '2026-01-01Z'),
		('r2', 'mock', 'txn', 1, now(), true, 'FT1', 'n', '2026-01-02Z'),
		('r3', 'mock', 'txn', 1, now(), false, '', '', '2026-01-03Z'),
		('r4', 'mock', 'txn', 1, now(), true, 'ft-26.001', 'n', '2026-01-04Z'),
		('r5', 'mock', 'txn', 1, now(), true, 'FT26/001', 'n', '2026-01-05Z'),
		('r6', 'mock', 'txn', 1, now(), true, '--', 'n', '2026-01-06Z')`)
	mustExec(t, pool, `INSERT INTO reconciliation_items (rule, subject_id, ours, theirs, first_seen, last_seen) VALUES ('gone_rule', 's', '', '', now(), now())`)
	mustExec(t, pool, `INSERT INTO payment_account_status (user_id, status, changed_at) VALUES ('u', '4', now())`)
	up := migrationSQL(t, "0015_causes_and_codes.up.sql")
	mustExec(t, pool, up)
	got := scalar[string](t, pool, `SELECT string_agg(concat_ws('|', id, bank_code, account_number, account_name), '; ' ORDER BY id) FROM payout_requests`)
	if want := "a|VCB|0123456789|DANG THI DAO; b|VCB||; c|VCB||; d|VCB||; e|VCB||"; got != want {
		t.Errorf("payouts = %q, want %q", got, want)
	}
	got = scalar[string](t, pool, `SELECT string_agg(concat_ws('|', id, bank_reference, by_hand_reason), '; ' ORDER BY id) FROM provider_refunds`)
	if !strings.HasPrefix(got, "r1|FT1|other; r2|FT1DUP2|other; r3|") ||
		!strings.HasSuffix(got, "r4|FT26001|other; r5|FT26001DUP2|other; r6|UNKNOWN|other") {
		t.Errorf("refunds = %q", got)
	}
	if n := scalar[int](t, pool, `SELECT (SELECT count(*) FROM reconciliation_items) + (SELECT count(*) FROM payment_account_status)`); n != 0 {
		t.Errorf("rows with an unknown word = %d", n)
	}
	mustExec(t, pool, migrationSQL(t, "0015_causes_and_codes.down.sql"))
	mustExec(t, pool, up)
}
