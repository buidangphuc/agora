package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var (
	ErrCodFlagNotFound = errors.New("seller flag not found")
	ErrCodFlagNotOpen  = errors.New("seller flag is not open")
)

const (
	CodFlagOpen      = "open"
	CodFlagResolved  = "resolved"
	CodFlagDismissed = "dismissed"
	CodFlagActioned  = "actioned"
)

const maxSettledReturns = 20

type CodFlagRule struct {
	Window    time.Duration
	MinOrders int
	Percent   int
}

func (c CodFlagRule) enabled() bool { return c.MinOrders > 0 }

type SettledReturn struct {
	ReturnID     string
	OrderID      string
	RefundAmount int64
	SettledAt    time.Time
}

type SellerCodFlag struct {
	ID             string
	SellerID       string
	SettledCount   int32
	DeliveredCount int32
	WindowStart    time.Time
	Status         string
	CreatedAt      time.Time
	ResolvedAt     *time.Time
	Outcome        string
	Note           string
	SettledReturns []SettledReturn
}

type CodFlagCursor struct {
	CreatedAt time.Time
	ID        string
}

type CodFlagRepository interface {
	ListCodFlags(ctx context.Context, status string, after CodFlagCursor, limit int) ([]SellerCodFlag, int64, error)
	GetCodFlag(ctx context.Context, id string) (SellerCodFlag, error)
	ResolveCodFlag(ctx context.Context, id, outcome, note, resolver string) (SellerCodFlag, error)
}

func lockSeller(ctx context.Context, tx pgx.Tx, sellerID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('seller_cod_flag:' || $1, 0))`, sellerID); err != nil {
		return fmt.Errorf("lock the flag of the seller: %w", err)
	}
	return nil
}

func lockSellerOfReturn(ctx context.Context, tx pgx.Tx, returnID string) error {
	var seller string
	err := tx.QueryRow(ctx, `SELECT seller_id FROM order_returns WHERE id = $1`, returnID).Scan(&seller)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the seller of return %q: %w", returnID, err)
	}
	return lockSeller(ctx, tx, seller)
}

// flaggedUndos are the kind of a return, the kind of a goodwill refund and the actor whose goodwill refunds count.
func flaggedUndos() []any {
	return []any{
		enumtext.Of(orderv1.UndoKind_UNDO_KIND_RETURN), enumtext.Of(orderv1.UndoKind_UNDO_KIND_GOODWILL),
		enumtext.Of(orderv1.UndoActor_UNDO_ACTOR_SELLER),
	}
}

const countSettlementsSQL = `WITH w AS (
		SELECT GREATEST(now() - make_interval(secs => $2::float8),
			(SELECT max(resolved_at) FROM seller_cod_flags WHERE seller_id = $1)) AS start
	), settled AS (
		SELECT DISTINCT r.order_id AS id FROM order_returns r JOIN order_undos u ON u.return_id = r.id, w
		WHERE r.seller_id = $1 AND (u.cash_reported_at > w.start AND (u.kind = $3 OR u.kind = $4 AND u.actor = $5)
			AND (u.ruled_at IS NULL OR u.cash_reported_at < u.ruled_at) OR u.ruled_at > w.start)
	), delivered AS (
		SELECT o.id FROM orders o, w
		WHERE o.seller_id = $1 AND o.payment_method = ANY($6) AND o.completed_at > w.start
		UNION
		SELECT id FROM settled
	)
	SELECT w.start, (SELECT count(*) FROM settled), (SELECT count(*) FROM delivered) FROM w`

func (c CodFlagRule) raise(ctx context.Context, tx pgx.Tx, sellerID string) error {
	var start time.Time
	var settled, delivered int64
	if err := tx.QueryRow(ctx, countSettlementsSQL, append(append([]any{sellerID, durSecs(c.Window)}, flaggedUndos()...), cashMethods)...).Scan(&start, &settled, &delivered); err != nil {
		return fmt.Errorf("count the settlements of the seller: %w", err)
	}
	if settled < int64(c.MinOrders) || settled*100 <= int64(c.Percent)*delivered {
		return nil
	}
	upsert := fmt.Sprintf(`INSERT INTO seller_cod_flags (id, seller_id, settled_count, delivered_count, window_start)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (seller_id) WHERE status = '%s'
		DO UPDATE SET settled_count = EXCLUDED.settled_count, delivered_count = EXCLUDED.delivered_count, window_start = EXCLUDED.window_start`, CodFlagOpen)
	if _, err := tx.Exec(ctx, upsert, uuid.NewString(), sellerID, settled, delivered, start); err != nil {
		return fmt.Errorf("raise the flag of the seller: %w", err)
	}
	return nil
}

type PostgresCodFlagRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresCodFlagRepository(pool *pgxpool.Pool) *PostgresCodFlagRepository {
	return &PostgresCodFlagRepository{pool: pool}
}

const codFlagColumns = `id, seller_id, settled_count, delivered_count, window_start, status, created_at, resolved_at, COALESCE(outcome, ''), note`

func scanCodFlag(row pgx.Row) (SellerCodFlag, error) {
	var f SellerCodFlag
	err := row.Scan(&f.ID, &f.SellerID, &f.SettledCount, &f.DeliveredCount, &f.WindowStart, &f.Status, &f.CreatedAt, &f.ResolvedAt, &f.Outcome, &f.Note)
	return f, err
}

func (r *PostgresCodFlagRepository) ListCodFlags(ctx context.Context, status string, after CodFlagCursor, limit int) ([]SellerCodFlag, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM seller_cod_flags WHERE status = $1`, status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count seller flags: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+codFlagColumns+` FROM seller_cod_flags
		WHERE status = $1 AND (created_at, id) > ($2, $3) ORDER BY created_at, id LIMIT $4`, status, after.CreatedAt, after.ID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list seller flags: %w", err)
	}
	flags, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SellerCodFlag, error) { return scanCodFlag(row) })
	if err != nil {
		return nil, 0, fmt.Errorf("list seller flags: %w", err)
	}
	if err := r.addSettledReturns(ctx, flags); err != nil {
		return nil, 0, err
	}
	return flags, total, nil
}

func (r *PostgresCodFlagRepository) addSettledReturns(ctx context.Context, flags []SellerCodFlag) error {
	if len(flags) == 0 {
		return nil
	}
	sellers := make([]string, 0, len(flags))
	for _, f := range flags {
		sellers = append(sellers, f.SellerID)
	}
	rows, err := r.pool.Query(ctx, `SELECT s.id, r.id, r.order_id, r.value, r.settled_at
		FROM (SELECT DISTINCT unnest($1::text[]) AS id) s
		CROSS JOIN LATERAL (
			SELECT ret.id, ret.order_id, u.value, COALESCE(u.ruled_at, u.cash_reported_at) AS settled_at FROM order_returns ret
			JOIN order_undos u ON u.return_id = ret.id
			WHERE ret.seller_id = s.id AND (u.cash_reported_at IS NOT NULL AND (u.kind = $3 OR u.kind = $4 AND u.actor = $5) OR u.ruled_at IS NOT NULL)
			ORDER BY settled_at DESC, ret.id LIMIT $2
		) r
		ORDER BY s.id, r.settled_at DESC, r.id`, append([]any{sellers, maxSettledReturns}, flaggedUndos()...)...)
	if err != nil {
		return fmt.Errorf("list the settled returns of the flags: %w", err)
	}
	defer rows.Close()
	bySeller := map[string][]SettledReturn{}
	for rows.Next() {
		var seller string
		var ret SettledReturn
		if err := rows.Scan(&seller, &ret.ReturnID, &ret.OrderID, &ret.RefundAmount, &ret.SettledAt); err != nil {
			return fmt.Errorf("scan a settled return: %w", err)
		}
		bySeller[seller] = append(bySeller[seller], ret)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list the settled returns of the flags: %w", err)
	}
	for i := range flags {
		flags[i].SettledReturns = bySeller[flags[i].SellerID]
	}
	return nil
}

func (r *PostgresCodFlagRepository) GetCodFlag(ctx context.Context, id string) (SellerCodFlag, error) {
	f, err := scanCodFlag(r.pool.QueryRow(ctx, `SELECT `+codFlagColumns+` FROM seller_cod_flags WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerCodFlag{}, ErrCodFlagNotFound
	}
	if err != nil {
		return SellerCodFlag{}, fmt.Errorf("get seller flag %q: %w", id, err)
	}
	return f, nil
}

func (r *PostgresCodFlagRepository) ResolveCodFlag(ctx context.Context, id, outcome, note, resolver string) (SellerCodFlag, error) {
	flag, err := r.GetCodFlag(ctx, id)
	if err != nil {
		return SellerCodFlag{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return SellerCodFlag{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSeller(ctx, tx, flag.SellerID); err != nil {
		return SellerCodFlag{}, err
	}
	flag, err = scanCodFlag(tx.QueryRow(ctx, `UPDATE seller_cod_flags
		SET status = $5, resolved_at = clock_timestamp(), resolved_by = $2, outcome = $3, note = $4
		WHERE id = $1 AND status = $6 RETURNING `+codFlagColumns, id, resolver, outcome, note, CodFlagResolved, CodFlagOpen))
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerCodFlag{}, ErrCodFlagNotOpen
	}
	if err != nil {
		return SellerCodFlag{}, fmt.Errorf("resolve seller flag %q: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return SellerCodFlag{}, fmt.Errorf("commit tx: %w", err)
	}
	return flag, nil
}
