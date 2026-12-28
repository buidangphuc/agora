package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

// ErrFeeReferenceConflict is returned by AppendDebitOnce when the reference already
// booked an entry of a different amount.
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
	// AppendDebitOnce is a debit of the whole balance, held money included, idempotent on
	// (Type, ReferenceID): an existing entry for the reference is returned with
	// created=false before any balance check, or ErrFeeReferenceConflict when its amount
	// differs from e.Amount.
	AppendDebitOnce(ctx context.Context, e LedgerEntry) (entry LedgerEntry, created bool, err error)
	// Balance returns SUM(amount) over the seller's entries (0 when none).
	Balance(ctx context.Context, sellerID string) (int64, error)
	SellerFunds(ctx context.Context, sellerIDs []string) (map[string]Withdrawal, error)
	PayoutFunds(ctx context.Context, payouts []PayoutRef) ([]Withdrawal, error)
	XuIncome(ctx context.Context, sellerIDs []string, since time.Time) (map[string]XuIncome, error)
	// ListEntries returns a page of the seller's entries, newest first, plus the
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

// AppendDebitOnce takes the seller lock, returns the existing entry for the reference
// first (a replay must succeed whatever the balance now is), then checks and inserts.
func (r *PostgresLedgerRepository) AppendDebitOnce(ctx context.Context, e LedgerEntry) (LedgerEntry, bool, error) {
	if e.Amount >= 0 {
		return LedgerEntry{}, false, ErrInvalidAmount
	}
	if e.ReferenceID == "" {
		return LedgerEntry{}, false, ErrReferenceRequired
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LedgerEntry{}, false, fmt.Errorf("begin debit tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockSeller(ctx, tx, e.SellerID); err != nil {
		return LedgerEntry{}, false, err
	}
	e = NormalizeEntry(e)
	existing, err := entryByReference(ctx, tx, e.Type, e.ReferenceID)
	switch {
	case err == nil:
		if existing.Amount != e.Amount || existing.SellerID != e.SellerID {
			return LedgerEntry{}, false, ErrFeeReferenceConflict
		}
		return existing, false, nil
	case !errors.Is(err, ErrLedgerEntryNotFound):
		return LedgerEntry{}, false, err
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`, e.SellerID).Scan(&balance); err != nil {
		return LedgerEntry{}, false, fmt.Errorf("sum ledger balance: %w", err)
	}
	if balance < -e.Amount {
		return LedgerEntry{}, false, ErrInsufficientBalance
	}
	if err := insertLedger(ctx, tx, e); err != nil {
		return LedgerEntry{}, false, fmt.Errorf("insert ledger entry: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return LedgerEntry{}, false, fmt.Errorf("commit debit: %w", err)
	}
	return e, true, nil
}

// heldCreditsSQL lists the sellers' COMPLETED credits of orders without a released_orders
// row, each net of what its order took back.
const heldCreditsSQL = `SELECT c.seller_id,
		(c.amount + COALESCE((SELECT SUM(d.amount) FROM wallet_ledger d
			JOIN payment_refunds r ON r.id = d.reference_id
			WHERE d.type IN ('REFUND_DEDUCTION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK') AND r.payment_id = c.reference_id), 0)
		+ COALESCE((SELECT SUM(m.amount) FROM wallet_ledger m
			WHERE m.type = 'COMMISSION' AND m.reference_id = c.reference_id), 0))::BIGINT AS net
	FROM wallet_ledger c
	WHERE c.seller_id = ANY($1) AND c.type = 'ORDER_SETTLEMENT' AND c.status = 'COMPLETED'
		AND NOT EXISTS (SELECT 1 FROM payment_transactions t JOIN released_orders o ON o.order_id = t.order_id WHERE t.id = c.reference_id)
	UNION ALL
	SELECT c.seller_id,
		(c.amount + COALESCE((SELECT SUM(d.amount) FROM wallet_ledger d
			JOIN cod_share_reversals r ON r.return_id = d.reference_id
			WHERE d.type = 'COD_SHARE_REVERSAL' AND r.order_id = c.reference_id), 0))::BIGINT
	FROM wallet_ledger c
	WHERE c.seller_id = ANY($1) AND c.type = 'COD_PLATFORM_SHARE'
		AND NOT EXISTS (SELECT 1 FROM released_orders o WHERE o.order_id = c.reference_id)`

// lockSeller takes the per-seller transaction-scoped advisory lock that serialises every
// write which reads or changes a seller's balance (payouts, credits, deductions).
func lockSeller(ctx context.Context, q DBTX, sellerID string) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('wallet_ledger:' || $1, 0))`, sellerID); err != nil {
		return fmt.Errorf("lock seller ledger: %w", err)
	}
	return nil
}

func (r *PostgresLedgerRepository) Balance(ctx context.Context, sellerID string) (int64, error) {
	const q = `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`
	var balance int64
	if err := r.pool.QueryRow(ctx, q, sellerID).Scan(&balance); err != nil {
		return 0, fmt.Errorf("sum ledger balance: %w", err)
	}
	return balance, nil
}

const sellerFundsSQL = `WITH credits AS (` + heldCreditsSQL + `)
	SELECT
		COALESCE((SELECT SUM(l.amount) FROM wallet_ledger l WHERE l.seller_id = s.id), 0)::BIGINT,
		COALESCE((SELECT SUM(GREATEST(c.net, 0)) FROM credits c WHERE c.seller_id = s.id), 0)::BIGINT,
		COALESCE((SELECT -SUM(f.amount) FROM wallet_ledger f
			WHERE f.seller_id = s.id AND f.type = 'SUBSCRIPTION_FEE' AND f.created_at > s.since), 0)::BIGINT
	FROM unnest($1::text[], $2::timestamptz[]) WITH ORDINALITY AS s(id, since, n)
	ORDER BY s.n`

func queryFunds(ctx context.Context, q DBTX, sellerIDs []string, since []*time.Time) ([]Withdrawal, error) {
	rows, err := q.Query(ctx, sellerFundsSQL, sellerIDs, since)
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

func (r *PostgresLedgerRepository) ListEntries(ctx context.Context, sellerID string, offset, limit int) ([]LedgerEntry, int64, error) {
	const countQ = `SELECT COUNT(*) FROM wallet_ledger WHERE seller_id = $1`
	var total int64
	if err := r.pool.QueryRow(ctx, countQ, sellerID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count ledger entries: %w", err)
	}

	const q = `SELECT ` + ledgerColumns + ` FROM wallet_ledger
		WHERE seller_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, q, sellerID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list ledger entries: %w", err)
	}
	defer rows.Close()

	var result []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := scanLedgerEntry(rows, &e); err != nil {
			return nil, 0, fmt.Errorf("scan ledger entry: %w", err)
		}
		result = append(result, e)
	}
	return result, total, rows.Err()
}

var _ LedgerRepository = (*PostgresLedgerRepository)(nil)
