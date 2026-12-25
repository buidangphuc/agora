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
	// AppendDebit atomically checks the seller's balance and withdrawable amount under
	// hold and appends the debit entry (e.Amount < 0) in one step: it returns
	// ErrInsufficientBalance when -e.Amount exceeds the balance, a *FundsOnHoldError
	// (errors.Is ErrFundsOnHold) when it exceeds the withdrawable amount, appending
	// nothing either way. Concurrent debits for the same seller are serialized so neither
	// the balance nor the hold can be overdrawn. A zero hold disables the hold.
	AppendDebit(ctx context.Context, e LedgerEntry, hold Holdback) (LedgerEntry, error)
	// AppendDebitOnce is AppendDebit made idempotent on (Type, ReferenceID): an existing
	// entry for the reference is returned with created=false before any balance check, or
	// ErrFeeReferenceConflict when its amount differs from e.Amount.
	AppendDebitOnce(ctx context.Context, e LedgerEntry, hold Holdback) (entry LedgerEntry, created bool, err error)
	// Balance returns SUM(amount) over the seller's entries (0 when none).
	Balance(ctx context.Context, sellerID string) (int64, error)
	SellerFunds(ctx context.Context, sellerIDs []string, hold Holdback) (map[string]Withdrawal, error)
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
func (r *PostgresLedgerRepository) AppendDebit(ctx context.Context, e LedgerEntry, hold Holdback) (LedgerEntry, error) {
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
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`, e.SellerID).Scan(&balance); err != nil {
		return LedgerEntry{}, fmt.Errorf("sum ledger balance: %w", err)
	}
	credits, err := loadHeldCredits(ctx, tx, e.SellerID, hold)
	if err != nil {
		return LedgerEntry{}, err
	}
	if err := CheckWithdrawable(balance, -e.Amount, credits, hold); err != nil {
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
func (r *PostgresLedgerRepository) AppendDebitOnce(ctx context.Context, e LedgerEntry, hold Holdback) (LedgerEntry, bool, error) {
	if e.Amount >= 0 {
		return LedgerEntry{}, false, ErrInvalidAmount
	}
	if e.ReferenceID == "" {
		return LedgerEntry{}, false, ErrReferenceRequired
	}
	e = NormalizeEntry(e)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LedgerEntry{}, false, fmt.Errorf("begin debit tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockSeller(ctx, tx, e.SellerID); err != nil {
		return LedgerEntry{}, false, err
	}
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
	credits, err := loadHeldCredits(ctx, tx, e.SellerID, hold)
	if err != nil {
		return LedgerEntry{}, false, err
	}
	if err := CheckWithdrawable(balance, -e.Amount, credits, hold); err != nil {
		return LedgerEntry{}, false, err
	}
	if err := insertLedger(ctx, tx, e); err != nil {
		return LedgerEntry{}, false, fmt.Errorf("insert ledger entry: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return LedgerEntry{}, false, fmt.Errorf("commit debit: %w", err)
	}
	return e, true, nil
}

// heldCreditsSQL lists the sellers' in-window COMPLETED credits, each net of the refund
// deductions of every refund of the credited payment: a deduction references its refund,
// and the refund names the payment (payment-refund-model design D3). A COD_PLATFORM_SHARE is
// net of the reversals of the returns of its order. Served by
// idx_wallet_ledger_seller_created.
const heldCreditsSQL = `SELECT c.seller_id, c.created_at,
		(c.amount + COALESCE((SELECT SUM(d.amount) FROM wallet_ledger d
			JOIN payment_refunds r ON r.id = d.reference_id
			WHERE d.type IN ('REFUND_DEDUCTION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK') AND r.payment_id = c.reference_id), 0)
		+ COALESCE((SELECT SUM(m.amount) FROM wallet_ledger m
			WHERE m.type = 'COMMISSION' AND m.reference_id = c.reference_id), 0))::BIGINT AS net
	FROM wallet_ledger c
	WHERE c.seller_id = ANY($1) AND c.type = 'ORDER_SETTLEMENT' AND c.status = 'COMPLETED' AND c.created_at > $2
	UNION ALL
	SELECT c.seller_id, c.created_at,
		(c.amount + COALESCE((SELECT SUM(d.amount) FROM wallet_ledger d
			JOIN cod_share_reversals r ON r.return_id = d.reference_id
			WHERE d.type = 'COD_SHARE_REVERSAL' AND r.order_id = c.reference_id), 0))::BIGINT
	FROM wallet_ledger c
	WHERE c.seller_id = ANY($1) AND c.type = 'COD_PLATFORM_SHARE' AND c.created_at > $2`

func loadHeldCredits(ctx context.Context, q DBTX, sellerID string, h Holdback) ([]HeldCredit, error) {
	if !h.Enabled() {
		return nil, nil // a window of 0 skips the query
	}
	rows, err := q.Query(ctx, heldCreditsSQL, []string{sellerID}, h.Cutoff())
	if err != nil {
		return nil, fmt.Errorf("load held credits: %w", err)
	}
	defer rows.Close()
	var out []HeldCredit
	for rows.Next() {
		var c HeldCredit
		var seller string
		if err := rows.Scan(&seller, &c.CreatedAt, &c.Net); err != nil {
			return nil, fmt.Errorf("scan held credit: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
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
	const q = `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`
	var balance int64
	if err := r.pool.QueryRow(ctx, q, sellerID).Scan(&balance); err != nil {
		return 0, fmt.Errorf("sum ledger balance: %w", err)
	}
	return balance, nil
}

const sellerFundsSQL = `WITH credits AS (` + heldCreditsSQL + `)
	SELECT s.id,
		COALESCE((SELECT SUM(l.amount) FROM wallet_ledger l WHERE l.seller_id = s.id), 0)::BIGINT,
		COALESCE((SELECT SUM(GREATEST(c.net, 0)) FROM credits c WHERE $3 AND c.seller_id = s.id), 0)::BIGINT
	FROM unnest($1::text[]) AS s(id)`

func (r *PostgresLedgerRepository) SellerFunds(ctx context.Context, sellerIDs []string, hold Holdback) (map[string]Withdrawal, error) {
	rows, err := r.pool.Query(ctx, sellerFundsSQL, sellerIDs, hold.Cutoff(), hold.Enabled())
	if err != nil {
		return nil, fmt.Errorf("load seller funds: %w", err)
	}
	defer rows.Close()
	out := make(map[string]Withdrawal, len(sellerIDs))
	for rows.Next() {
		var id string
		var balance, held int64
		if err := rows.Scan(&id, &balance, &held); err != nil {
			return nil, fmt.Errorf("scan seller funds: %w", err)
		}
		out[id] = Withdrawal{Balance: balance, Held: held, Withdrawable: max(0, balance-held)}
	}
	return out, rows.Err()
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
