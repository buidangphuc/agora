package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// Ledger entry types (the names of WalletTransactionType without the prefix).
const (
	LedgerTypeOrderSettlement = "ORDER_SETTLEMENT"
	LedgerTypePayout          = "PAYOUT"
	LedgerTypeRefundDeduction = "REFUND_DEDUCTION"
	LedgerTypeSubscriptionFee = "SUBSCRIPTION_FEE"
)

// Ledger entry statuses (the names of WalletEntryStatus without the prefix).
const (
	LedgerStatusPending   = "PENDING"
	LedgerStatusCompleted = "COMPLETED"
	LedgerStatusRejected  = "REJECTED"
)

// LedgerEntry is a single append-only movement in a seller's wallet ledger. A
// seller's balance is SUM(amount) over their entries; sign encodes credit(+)/debit(-).
type LedgerEntry struct {
	ID       string
	SellerID string
	Type     string
	Amount   int64
	Status   string
	// ReferenceID is what the entry is about: the payment transaction id for an
	// ORDER_SETTLEMENT, the refund key (payment_refunds.id) for a REFUND_DEDUCTION
	// ("" = NULL, e.g. payouts and legacy credits). The store keeps (Type, ReferenceID)
	// unique when set: one credit per payment, one deduction per refund.
	ReferenceID string
	CreatedAt   time.Time
	// RateBps is the commission rate applied (COMMISSION rows only; 0 = NULL).
	RateBps int32
}

// ErrReferenceRequired is returned by AppendEntryOnce for an entry without a reference.
var ErrReferenceRequired = errors.New("reference id is required for an idempotent ledger entry")

// ErrFeeReferenceConflict is returned by ChargeFee when the reference already
// booked a fee of another amount or seller.
var ErrFeeReferenceConflict = errors.New("reference already used with a different amount")

// LedgerRepository is the storage port for the seller wallet ledger. Mirrors the
// PaymentRepository/WalletRepository layering: a Postgres impl for production and an
// in-memory impl for tests.
type LedgerRepository interface {
	// AppendEntry inserts a new ledger entry (assigning ID/CreatedAt when unset).
	AppendEntry(ctx context.Context, e LedgerEntry) (LedgerEntry, error)
	// AppendEntryOnce is AppendEntry made idempotent on (Type, ReferenceID): when an
	// entry with that key exists nothing is written and created is false (the existing
	// entry is returned). ReferenceID must be set.
	AppendEntryOnce(ctx context.Context, e LedgerEntry) (entry LedgerEntry, created bool, err error)
	// AppendDebit atomically checks the seller's balance and withdrawable amount and
	// appends the debit entry (e.Amount < 0) in one step: it returns
	// ErrInsufficientBalance when -e.Amount exceeds the balance, ErrFundsOnHold when it
	// exceeds the withdrawable amount, appending nothing either way. Concurrent debits
	// for the same seller are serialized.
	AppendDebit(ctx context.Context, e LedgerEntry) (LedgerEntry, error)
	// ChargeFee takes a subscription fee from the whole balance, held money included,
	// once per reference: a replay answers with the stored batch and created=false before
	// any balance check, or ErrFeeReferenceConflict when the seller or the amount differs.
	ChargeFee(ctx context.Context, sellerID string, amount int64, referenceID string) (batchID string, created bool, err error)
	// Balance returns the sum of the seller's entries in the ledger (0 when none).
	Balance(ctx context.Context, sellerID string) (int64, error)
	SellerFunds(ctx context.Context, sellerIDs []string) (map[string]Withdrawal, error)
	PayoutFunds(ctx context.Context, payouts []PayoutRef) ([]Withdrawal, error)
	XuIncome(ctx context.Context, sellerIDs []string, since time.Time) (map[string]XuIncome, error)
	// ListEntries returns a page of the seller's wallet lines, newest first, plus the
	// total count for the seller. offset/limit are already clamped by the caller.
	ListEntries(ctx context.Context, sellerID string, offset, limit int) ([]LedgerEntry, int64, error)
}

// ── Postgres Implementation ──────────────────────────────────────────

type PostgresLedgerRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresLedgerRepository(pool *pgxpool.Pool) *PostgresLedgerRepository {
	return &PostgresLedgerRepository{pool: pool}
}

const ledgerColumns = `id, seller_id, type, amount, status, reference_id, created_at`

const insertLedgerSQL = `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7)`

// insertLedgerOnceSQL writes nothing when (type, reference_id) is taken.
const insertLedgerOnceSQL = insertLedgerSQL + `
	ON CONFLICT (type, reference_id) WHERE reference_id IS NOT NULL DO NOTHING`

const insertLedgerOnceRateSQL = `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id, created_at, commission_rate_bps)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	ON CONFLICT (type, reference_id) WHERE reference_id IS NOT NULL DO NOTHING`

func NormalizeEntry(e LedgerEntry) LedgerEntry {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.Status == "" {
		e.Status = LedgerStatusCompleted
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	return e
}

// nullIfEmpty maps "" to SQL NULL.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func scanLedgerEntry(row pgx.Row, e *LedgerEntry) error {
	var ref *string
	if err := row.Scan(&e.ID, &e.SellerID, &e.Type, &e.Amount, &e.Status, &ref, &e.CreatedAt); err != nil {
		return err
	}
	if ref != nil {
		e.ReferenceID = *ref
	}
	return nil
}

func insertLedger(ctx context.Context, q DBTX, e LedgerEntry) error {
	_, err := q.Exec(ctx, insertLedgerSQL, e.ID, e.SellerID, e.Type, e.Amount, e.Status, nullIfEmpty(e.ReferenceID), e.CreatedAt)
	return err
}

// insertLedgerOnce inserts e unless (Type, ReferenceID) exists; it then returns the
// existing entry and created=false.
func insertLedgerOnce(ctx context.Context, q DBTX, e LedgerEntry) (LedgerEntry, bool, error) {
	if e.ReferenceID == "" {
		return LedgerEntry{}, false, ErrReferenceRequired
	}
	e = NormalizeEntry(e)
	sql, args := insertLedgerOnceSQL, []any{e.ID, e.SellerID, e.Type, e.Amount, e.Status, e.ReferenceID, e.CreatedAt}
	if e.RateBps > 0 {
		sql, args = insertLedgerOnceRateSQL, append(args, e.RateBps)
	}
	tag, err := q.Exec(ctx, sql, args...)
	if err != nil {
		return LedgerEntry{}, false, fmt.Errorf("insert ledger entry once: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return e, true, nil
	}
	existing, err := entryByReference(ctx, q, e.Type, e.ReferenceID)
	if err != nil {
		return LedgerEntry{}, false, err
	}
	return existing, false, nil
}

// entryByReference loads the entry of type typ for reference ref (ErrLedgerEntryNotFound
// when none).
func entryByReference(ctx context.Context, q DBTX, typ, ref string) (LedgerEntry, error) {
	const sel = `SELECT ` + ledgerColumns + ` FROM wallet_ledger WHERE type = $1 AND reference_id = $2`
	var e LedgerEntry
	if err := scanLedgerEntry(q.QueryRow(ctx, sel, typ, ref), &e); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LedgerEntry{}, ErrLedgerEntryNotFound
		}
		return LedgerEntry{}, fmt.Errorf("load ledger entry by reference: %w", err)
	}
	return e, nil
}

// ErrLedgerEntryNotFound is returned when no entry has the requested key.
var ErrLedgerEntryNotFound = errors.New("ledger entry not found")

func (r *PostgresLedgerRepository) AppendEntry(ctx context.Context, e LedgerEntry) (LedgerEntry, error) {
	e = NormalizeEntry(e)
	if err := insertLedger(ctx, r.pool, e); err != nil {
		return LedgerEntry{}, fmt.Errorf("insert ledger entry: %w", err)
	}
	return e, nil
}

func (r *PostgresLedgerRepository) AppendEntryOnce(ctx context.Context, e LedgerEntry) (LedgerEntry, bool, error) {
	return insertLedgerOnce(ctx, r.pool, e)
}

// AppendDebit takes a per-seller transaction-scoped advisory lock, then sums the
// balance and inserts the debit in the same transaction. The lock (not row
// locking: a ledger has no single row to lock for a seller with no entries) makes
// concurrent payouts for one seller run one after another; other sellers are
// unaffected.
func (r *PostgresLedgerRepository) AppendDebit(ctx context.Context, e LedgerEntry) (LedgerEntry, error) {
	if e.Amount >= 0 {
		return LedgerEntry{}, ErrInvalidAmount
	}
	e = NormalizeEntry(e)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LedgerEntry{}, fmt.Errorf("begin debit tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if err := lockSeller(ctx, tx, e.SellerID); err != nil {
		return LedgerEntry{}, err
	}
	funds, err := sellerFundsOf(ctx, tx, e.SellerID)
	if err != nil {
		return LedgerEntry{}, err
	}
	if err := CheckWithdrawable(funds, -e.Amount); err != nil {
		return LedgerEntry{}, err
	}
	if err := insertLedger(ctx, tx, e); err != nil {
		return LedgerEntry{}, fmt.Errorf("insert ledger entry: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return LedgerEntry{}, fmt.Errorf("commit debit: %w", err)
	}
	return e, nil
}

// ChargeFee takes the seller lock, answers a stored batch first (a replay must succeed
// whatever the balance now is), then checks the balance and writes the batch.
func (r *PostgresLedgerRepository) ChargeFee(ctx context.Context, sellerID string, amount int64, referenceID string) (string, bool, error) {
	if amount <= 0 {
		return "", false, ErrInvalidAmount
	}
	if referenceID == "" {
		return "", false, ErrReferenceRequired
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", false, fmt.Errorf("begin fee tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return "", false, err
	}
	batch := books.FeeBatch(sellerID, referenceID, amount)
	var storedSeller string
	var storedAmount int64
	err = tx.QueryRow(ctx, `SELECT b.seller_id, e.amount FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
		WHERE b.batch_id = $1 AND e.account = $2`, batch.ID, string(books.Fee)).Scan(&storedSeller, &storedAmount)
	switch {
	case err == nil:
		if storedSeller != sellerID || storedAmount != amount {
			return "", false, ErrFeeReferenceConflict
		}
		return batch.ID, false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return "", false, fmt.Errorf("load fee batch: %w", err)
	}
	funds, err := sellerFundsOf(ctx, tx, sellerID)
	if err != nil {
		return "", false, err
	}
	if funds.Balance < amount {
		return "", false, ErrInsufficientBalance
	}
	if _, err := books.Write(ctx, tx, batch); err != nil {
		if errors.Is(err, books.ErrBatchConflict) {
			return "", false, ErrFeeReferenceConflict
		}
		return "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, fmt.Errorf("commit fee: %w", err)
	}
	return batch.ID, true, nil
}

// lockSeller takes the per-seller transaction-scoped advisory lock that serialises every
// write which reads or changes a seller's balance (payouts, credits, deductions).
func lockSeller(ctx context.Context, q DBTX, sellerID string) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('wallet_ledger:' || $1, 0))`, sellerID); err != nil {
		return fmt.Errorf("lock seller ledger: %w", err)
	}
	return nil
}

func (r *PostgresLedgerRepository) Balance(ctx context.Context, sellerID string) (int64, error) {
	const q = `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account = $1 AND owner_id = $2`
	var balance int64
	if err := r.pool.QueryRow(ctx, q, string(books.Seller), sellerID).Scan(&balance); err != nil {
		return 0, fmt.Errorf("sum ledger balance: %w", err)
	}
	return balance, nil
}

// sellerFundsSQL holds, for each order that is not released, the sum of the seller's entries of it, never below 0.
// Payouts and fees have no order: they count in the balance and never in the hold.
const sellerFundsSQL = `WITH wanted AS (SELECT id, since, n FROM unnest($1::text[], $2::timestamptz[]) WITH ORDINALITY AS s(id, since, n)),
	per_order AS (
		SELECT e.owner_id, e.order_id, SUM(e.amount) AS net
		FROM ledger_entries e WHERE e.account = $3 AND e.owner_id = ANY($1) GROUP BY e.owner_id, e.order_id)
	SELECT COALESCE(SUM(p.net), 0)::BIGINT,
		COALESCE(SUM(GREATEST(p.net, 0)) FILTER (WHERE p.order_id <> '' AND r.order_id IS NULL), 0)::BIGINT,
		COALESCE((SELECT -SUM(e.amount) FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
			WHERE b.seller_id = w.id AND b.kind = $4 AND b.created_at > w.since AND e.account = $3), 0)::BIGINT
	FROM wanted w LEFT JOIN per_order p ON p.owner_id = w.id LEFT JOIN released_orders r ON r.order_id = p.order_id
	GROUP BY w.id, w.since, w.n ORDER BY w.n`

func queryFunds(ctx context.Context, q DBTX, sellerIDs []string, since []*time.Time) ([]Withdrawal, error) {
	rows, err := q.Query(ctx, sellerFundsSQL, sellerIDs, since, string(books.Seller), string(books.KindFee))
	if err != nil {
		return nil, fmt.Errorf("load seller funds: %w", err)
	}
	defer rows.Close()
	out := make([]Withdrawal, 0, len(sellerIDs))
	for rows.Next() {
		var w Withdrawal
		if err := rows.Scan(&w.Balance, &w.Held, &w.Fees); err != nil {
			return nil, fmt.Errorf("scan seller funds: %w", err)
		}
		w.Withdrawable = max(0, w.Balance-w.Held)
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load seller funds: %w", err)
	}
	if len(out) != len(sellerIDs) {
		return nil, fmt.Errorf("load seller funds: %d rows for %d sellers", len(out), len(sellerIDs))
	}
	return out, nil
}

func sellerFundsOf(ctx context.Context, q DBTX, sellerID string) (Withdrawal, error) {
	out, err := queryFunds(ctx, q, []string{sellerID}, []*time.Time{nil})
	if err != nil {
		return Withdrawal{}, err
	}
	return out[0], nil
}

func (r *PostgresLedgerRepository) SellerFunds(ctx context.Context, sellerIDs []string) (map[string]Withdrawal, error) {
	funds, err := queryFunds(ctx, r.pool, sellerIDs, make([]*time.Time, len(sellerIDs)))
	if err != nil {
		return nil, err
	}
	out := make(map[string]Withdrawal, len(sellerIDs))
	for i, id := range sellerIDs {
		out[id] = funds[i]
	}
	return out, nil
}

func (r *PostgresLedgerRepository) PayoutFunds(ctx context.Context, payouts []PayoutRef) ([]Withdrawal, error) {
	ids := make([]string, len(payouts))
	since := make([]*time.Time, len(payouts))
	for i := range payouts {
		ids[i], since[i] = payouts[i].SellerID, &payouts[i].RequestedAt
	}
	return queryFunds(ctx, r.pool, ids, since)
}

const walletLinesFrom = ` FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
	JOIN unnest($2::text[], $3::text[], $4::int[]) AS l (kind, account, type) ON l.kind = b.kind AND l.account = e.account`

func (r *PostgresLedgerRepository) ListEntries(ctx context.Context, sellerID string, offset, limit int) ([]LedgerEntry, int64, error) {
	kinds, accounts, types := walletLineColumns()
	const countQ = `SELECT COUNT(*) FROM (SELECT 1` + walletLinesFrom + ` WHERE b.seller_id = $1 GROUP BY b.batch_id, l.type) g`
	var total int64
	if err := r.pool.QueryRow(ctx, countQ, sellerID, kinds, accounts, types).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count wallet lines: %w", err)
	}

	const q = `SELECT b.batch_id, l.type, b.reference_id, b.created_at, (-SUM(e.amount))::BIGINT, COALESCE(p.status, 0)` + walletLinesFrom + `
		LEFT JOIN payout_requests p ON b.kind = ANY($5) AND p.id = b.reference_id
		WHERE b.seller_id = $1 GROUP BY b.batch_id, l.type, p.status
		ORDER BY b.created_at DESC, b.batch_id DESC, l.type
		LIMIT $6 OFFSET $7`
	rows, err := r.pool.Query(ctx, q, sellerID, kinds, accounts, types, payoutKinds, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list wallet lines: %w", err)
	}
	defer rows.Close()

	var result []LedgerEntry
	for rows.Next() {
		var batchID, referenceID string
		var typ, payout int32
		var at time.Time
		var amount int64
		if err := rows.Scan(&batchID, &typ, &referenceID, &at, &amount, &payout); err != nil {
			return nil, 0, fmt.Errorf("scan wallet line: %w", err)
		}
		result = append(result, NewWalletEntry(sellerID, batchID, referenceID,
			paymentv1.WalletTransactionType(typ), amount, PayoutStatus(payout), at))
	}
	return result, total, rows.Err()
}

var _ LedgerRepository = (*PostgresLedgerRepository)(nil)
