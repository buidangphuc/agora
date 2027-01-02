package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

// ErrVoucherNotFound is returned when a voucher lookup misses.
var ErrVoucherNotFound = errors.New("voucher not found")

var ErrDuplicateCode = errors.New("voucher code already exists")

// ErrVoucherInactive is returned when an update targets a deactivated voucher.
var ErrVoucherInactive = errors.New("voucher inactive")

// ErrVoucherQuota is returned when a quota change would lower the quota, drop it
// below the used count, or turn an unlimited voucher into a finite one.
var ErrVoucherQuota = errors.New("voucher quota change refused")

var (
	ErrSaveLimit           = errors.New("too many saved vouchers")
	ErrVoucherNotDeletable = errors.New("voucher cannot be deleted")
)

var ErrVoucherKind = errors.New("voucher kind does not allow this change")

// Voucher is the persistence-layer view of a voucher. Field semantics mirror
// platform.promotion.v1.Voucher; the mapping to/from the wire type lives in the
// service layer.
type Voucher struct {
	ID            string
	Code          string
	Scope         int32
	SellerID      string
	DiscountType  int32
	DiscountValue int64
	MinSpend      int64
	MaxDiscount   int64
	Quota         int64
	Used          int64
	StartsAt      time.Time
	EndsAt        time.Time
	Active        bool
	DeactivatedAt time.Time
	OwnerUserID   string
	Kind          int32
	PerUserLimit  int32
	NewUserOnly   bool
	ArchivedAt    time.Time
	Saved         bool
}

const (
	VoucherScopeShop     = int32(promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP)
	VoucherScopePlatform = int32(promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM)
	DiscountTypePercent  = int32(promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT)
	DiscountTypeFixed    = int32(promotionv1.DiscountType_DISCOUNT_TYPE_FIXED)
)

func (v Voucher) Runs(now time.Time) bool {
	return v.Active && (v.EndsAt.IsZero() || v.EndsAt.After(now))
}

var ErrVoucherOfShop = fmt.Errorf("%w: it is of a shop", ErrVoucherNotDeletable)

var ErrVoucherBound = fmt.Errorf("%w: it is bound to a user", ErrVoucherNotDeletable)

var ErrVoucherStillRunning = fmt.Errorf("%w: it is still running", ErrVoucherNotDeletable)

func (v Voucher) CheckDeletable(now time.Time) error {
	switch {
	case !v.ArchivedAt.IsZero():
		return ErrVoucherNotFound
	case v.Scope == VoucherScopeShop || v.SellerID != "":
		return ErrVoucherOfShop
	case v.OwnerUserID != "":
		return ErrVoucherBound
	case v.Runs(now):
		return ErrVoucherStillRunning
	}
	return nil
}

const (
	VoucherKindStandard = int32(promotionv1.VoucherKind_VOUCHER_KIND_STANDARD)
	VoucherKindNewUser  = int32(promotionv1.VoucherKind_VOUCHER_KIND_NEW_USER)
)

type VoucherUpdate struct {
	EndsAt       time.Time
	Quota        int64
	PerUserLimit *int32
	NewUserOnly  *bool
}

func (u VoucherUpdate) ChangesPerUser() bool {
	return u.PerUserLimit != nil || u.NewUserOnly != nil
}

var newUserConflict = "ON CONFLICT (owner_user_id) WHERE kind = " + strconv.Itoa(int(VoucherKindNewUser)) + " DO NOTHING"

func NewUserConflictSQL() string { return newUserConflict }

type DeletionConfirm func(v Voucher, archive bool) error

// VoucherRepository is the persistence seam for vouchers.
type VoucherRepository interface {
	// Create inserts a new voucher. A blank ID is filled with a generated one.
	Create(ctx context.Context, v Voucher) (Voucher, error)
	// GetByCode looks a voucher up by its unique code (ErrVoucherNotFound on miss).
	GetByCode(ctx context.Context, code string) (Voucher, error)
	// GetByID looks a voucher up by surrogate id (ErrVoucherNotFound on miss).
	GetByID(ctx context.Context, id string) (Voucher, error)
	// List returns vouchers for a seller (empty sellerID = platform-scoped),
	// newest first, bounded by limit/offset.
	List(ctx context.Context, sellerID string, limit, offset int) ([]Voucher, error)
	// ListForUser returns the usable vouchers bound to the user and then the ones the user saved.
	ListForUser(ctx context.Context, userID string, now time.Time, limit int) ([]Voucher, error)
	// Save keeps a voucher for the user. It drops the saves of vouchers that no longer run and
	// returns ErrSaveLimit when limit others remain.
	Save(ctx context.Context, userID, voucherID string, now time.Time, limit int) error
	Unsave(ctx context.Context, userID, voucherID string) error
	// Delete removes a finished platform voucher, or archives it when a reservation points to it.
	// confirm gets that decision while the voucher is locked; its error cancels the deletion.
	Delete(ctx context.Context, id string, now time.Time, confirm DeletionConfirm) (archived bool, err error)
	// IncrementUsed atomically adds delta to a voucher's used counter.
	IncrementUsed(ctx context.Context, id string, delta int64) error
	// Deactivate marks a voucher inactive at the given time. It is idempotent: an
	// already inactive voucher keeps its original deactivated_at.
	Deactivate(ctx context.Context, id string, at time.Time) (Voucher, error)
	Update(ctx context.Context, id string, u VoucherUpdate) (Voucher, error)
	// Ping verifies the backing store is reachable.
	Ping(ctx context.Context) error
}

// ── Postgres implementation ──

// PostgresVoucherRepository persists vouchers in promotion_db.
type PostgresVoucherRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresVoucherRepository(pool *pgxpool.Pool) *PostgresVoucherRepository {
	return &PostgresVoucherRepository{pool: pool}
}

func (r *PostgresVoucherRepository) WithTombstoneSecret(secret string) *PostgresVoucherRepository {
	r.tombstoneSecret = secret
	return r
}

const voucherColumns = `id, code, scope, seller_id, discount_type, discount_value, min_spend, max_discount, quota, used, starts_at, ends_at, active, deactivated_at, owner_user_id, kind, per_user_limit, new_user_only, archived_at`

func scanVoucher(row pgx.Row, v *Voucher, more ...any) error {
	var startsAt, endsAt, deactivatedAt, archivedAt *time.Time
	if err := row.Scan(append([]any{
		&v.ID, &v.Code, &v.Scope, &v.SellerID, &v.DiscountType, &v.DiscountValue,
		&v.MinSpend, &v.MaxDiscount, &v.Quota, &v.Used, &startsAt, &endsAt,
		&v.Active, &deactivatedAt, &v.OwnerUserID, &v.Kind, &v.PerUserLimit, &v.NewUserOnly, &archivedAt,
	}, more...)...); err != nil {
		return err
	}
	v.StartsAt, v.EndsAt, v.DeactivatedAt, v.ArchivedAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
	if startsAt != nil {
		v.StartsAt = *startsAt
	}
	if endsAt != nil {
		v.EndsAt = *endsAt
	}
	if deactivatedAt != nil {
		v.DeactivatedAt = *deactivatedAt
	}
	if archivedAt != nil {
		v.ArchivedAt = *archivedAt
	}
	return nil
}

func (r *PostgresVoucherRepository) Create(ctx context.Context, v Voucher) (Voucher, error) {
	if v.ID == "" {
		v.ID = NewID()
	}
	if v.Kind == 0 {
		v.Kind = VoucherKindStandard
	}
	const q = `INSERT INTO vouchers (id, code, scope, seller_id, discount_type, discount_value, min_spend, max_discount, quota, used, starts_at, ends_at,
			owner_user_id, kind, per_user_limit, new_user_only)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, v.SellerID, v.OwnerUserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, q,
			v.ID, v.Code, v.Scope, v.SellerID, v.DiscountType, v.DiscountValue,
			v.MinSpend, v.MaxDiscount, v.Quota, v.Used, nullableTime(v.StartsAt), nullableTime(v.EndsAt),
			v.OwnerUserID, v.Kind, v.PerUserLimit, v.NewUserOnly,
		); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "vouchers_code_unique" {
				return fmt.Errorf("insert voucher: %w", ErrDuplicateCode)
			}
			return fmt.Errorf("insert voucher: %w", err)
		}
		return nil
	})
	if err != nil {
		return Voucher{}, err
	}
	v.Active = true
	v.DeactivatedAt = time.Time{}
	return v, nil
}

func (r *PostgresVoucherRepository) GetByCode(ctx context.Context, code string) (Voucher, error) {
	const q = `SELECT ` + voucherColumns + ` FROM vouchers WHERE code = $1`
	var v Voucher
	if err := scanVoucher(r.pool.QueryRow(ctx, q, code), &v); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Voucher{}, ErrVoucherNotFound
		}
		return Voucher{}, fmt.Errorf("get voucher by code: %w", err)
	}
	return v, nil
}

func (r *PostgresVoucherRepository) GetByID(ctx context.Context, id string) (Voucher, error) {
	const q = `SELECT ` + voucherColumns + ` FROM vouchers WHERE id = $1`
	var v Voucher
	if err := scanVoucher(r.pool.QueryRow(ctx, q, id), &v); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Voucher{}, ErrVoucherNotFound
		}
		return Voucher{}, fmt.Errorf("get voucher by id %q: %w", id, err)
	}
	return v, nil
}

func (r *PostgresVoucherRepository) List(ctx context.Context, sellerID string, limit, offset int) ([]Voucher, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `SELECT ` + voucherColumns + ` FROM vouchers WHERE seller_id = $1 AND owner_user_id = '' AND archived_at IS NULL AND ($1 = '' OR scope <> $4) ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, q, sellerID, limit, offset, VoucherScopePlatform)
	if err != nil {
		return nil, fmt.Errorf("list vouchers: %w", err)
	}
	defer rows.Close()
	var out []Voucher
	for rows.Next() {
		var v Voucher
		if err := scanVoucher(rows, &v); err != nil {
			return nil, fmt.Errorf("scan voucher: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *PostgresVoucherRepository) IncrementUsed(ctx context.Context, id string, delta int64) error {
	const q = `UPDATE vouchers SET used = used + $2, updated_at = now() WHERE id = $1`
	ct, err := r.pool.Exec(ctx, q, id, delta)
	if err != nil {
		return fmt.Errorf("increment voucher used: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrVoucherNotFound
	}
	return nil
}

func (r *PostgresVoucherRepository) Deactivate(ctx context.Context, id string, at time.Time) (Voucher, error) {
	const q = `UPDATE vouchers SET active = false, deactivated_at = COALESCE(deactivated_at, $2), updated_at = now()
		WHERE id = $1 RETURNING ` + voucherColumns
	var v Voucher
	if err := scanVoucher(r.pool.QueryRow(ctx, q, id, at), &v); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Voucher{}, ErrVoucherNotFound
		}
		return Voucher{}, fmt.Errorf("deactivate voucher %q: %w", id, err)
	}
	return v, nil
}

func (r *PostgresVoucherRepository) Update(ctx context.Context, id string, u VoucherUpdate) (Voucher, error) {
	const q = `UPDATE vouchers SET ends_at = COALESCE($2::timestamptz, ends_at),
			quota = CASE WHEN $3::bigint > 0 THEN $3::bigint ELSE quota END,
			per_user_limit = COALESCE($4::int, per_user_limit),
			new_user_only = COALESCE($5::boolean, new_user_only),
			updated_at = now()
		WHERE id = $1 AND active
			AND ($3::bigint <= 0 OR (quota > 0 AND $3::bigint >= quota AND $3::bigint >= used))
			AND (($4::int IS NULL AND $5::boolean IS NULL) OR kind = $6)
		RETURNING ` + voucherColumns
	var v Voucher
	err := scanVoucher(r.pool.QueryRow(ctx, q, id, nullableTime(u.EndsAt), u.Quota, u.PerUserLimit, u.NewUserOnly, VoucherKindStandard), &v)
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Voucher{}, fmt.Errorf("update voucher %q: %w", id, err)
	}
	cur, gerr := r.GetByID(ctx, id)
	if gerr != nil {
		return Voucher{}, gerr
	}
	switch {
	case !cur.Active:
		return Voucher{}, ErrVoucherInactive
	case u.ChangesPerUser() && cur.Kind != VoucherKindStandard:
		return Voucher{}, ErrVoucherKind
	default:
		return Voucher{}, ErrVoucherQuota
	}
}

func (r *PostgresVoucherRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

// nullableTime maps a zero time.Time to nil so it is stored as SQL NULL.
func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
