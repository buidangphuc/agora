package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

const OutboxTable = "outbox_events"

var (
	ErrNotFound    = errors.New("shop not found")
	ErrSlugTaken   = errors.New("slug is taken")
	ErrVersion     = errors.New("shop was changed in the meantime")
	ErrOwnerErased = errors.New("account was erased")
)

const columns = `shop_id, owner_id, name, slug, closed_by_owner, suspended, suspend_reason, suspend_reason_code,
	province_code, ward_code, tagline, banner_key, theme, version, created_at, updated_at`

type Postgres struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	ob, err := outbox.NewStore(pool, OutboxTable)
	if err != nil {
		panic(fmt.Sprintf("store: outbox over %s: %v", OutboxTable, err))
	}
	return &Postgres{pool: pool, outbox: ob}
}

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func scan(row pgx.Row) (shop.Shop, error) {
	var s shop.Shop
	err := row.Scan(&s.ID, &s.OwnerID, &s.Name, &s.Slug, &s.ClosedByOwner, &s.Suspended, &s.SuspendReason, &s.SuspendCode,
		&s.Province, &s.WardCode, &s.Tagline, &s.BannerKey, &s.Theme, &s.Version, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Shop{}, ErrNotFound
	}
	s.CreatedAt, s.UpdatedAt = s.CreatedAt.UTC(), s.UpdatedAt.UTC()
	return s, err
}

func (p *Postgres) get(ctx context.Context, column, value string) (shop.Shop, error) {
	return scan(p.pool.QueryRow(ctx, `SELECT `+columns+` FROM shops WHERE `+column+` = $1`, value))
}

func (p *Postgres) GetByID(ctx context.Context, id string) (shop.Shop, error) {
	return p.get(ctx, "shop_id", id)
}

func (p *Postgres) GetBySlug(ctx context.Context, slug string) (shop.Shop, error) {
	return p.get(ctx, "slug", slug)
}

func (p *Postgres) GetByOwner(ctx context.Context, ownerID string) (shop.Shop, error) {
	return p.get(ctx, "owner_id", ownerID)
}

func (p *Postgres) BatchGet(ctx context.Context, shopIDs, ownerIDs []string) ([]shop.Shop, error) {
	rows, err := p.pool.Query(ctx, `SELECT shop_id, owner_id, name, slug FROM shops
		WHERE shop_id = ANY($1) OR owner_id = ANY($2)`, shopIDs, ownerIDs)
	if err != nil {
		return nil, fmt.Errorf("batch get shops: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (shop.Shop, error) {
		var s shop.Shop
		err := row.Scan(&s.ID, &s.OwnerID, &s.Name, &s.Slug)
		return s, err
	})
}

func (p *Postgres) Create(ctx context.Context, s shop.Shop) (stored shop.Shop, created bool, err error) {
	err = p.inOwnerTx(ctx, s.OwnerID, func(tx pgx.Tx) error {
		if err := refuseErased(ctx, tx, s.OwnerID); err != nil {
			return err
		}
		existing, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM shops WHERE owner_id = $1`, s.OwnerID))
		if err == nil {
			stored = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		s.Version = 1
		s.CreatedAt = now()
		s.UpdatedAt = s.CreatedAt
		if _, err := tx.Exec(ctx, `INSERT INTO shops (`+columns+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
			s.ID, s.OwnerID, s.Name, s.Slug, s.ClosedByOwner, s.Suspended, s.SuspendReason, s.SuspendCode,
			s.Province, s.WardCode, s.Tagline, s.BannerKey, s.Theme, s.Version, s.CreatedAt, s.UpdatedAt); err != nil {
			return slugError(err)
		}
		stored, created = s, true
		return p.announce(ctx, tx, s)
	})
	if err != nil {
		return shop.Shop{}, false, err
	}
	return stored, created, nil
}

func (p *Postgres) Change(ctx context.Context, shopID string, apply func(*shop.Shop) error) (shop.Shop, error) {
	return p.change(ctx, shopID, nil, apply)
}

func (p *Postgres) Update(ctx context.Context, shopID string, expectedVersion int64, apply func(*shop.Shop) error) (shop.Shop, error) {
	return p.change(ctx, shopID, &expectedVersion, apply)
}

func (p *Postgres) change(ctx context.Context, shopID string, expectedVersion *int64, apply func(*shop.Shop) error) (shop.Shop, error) {
	var ownerID string
	err := p.pool.QueryRow(ctx, `SELECT owner_id FROM shops WHERE shop_id = $1`, shopID).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Shop{}, ErrNotFound
	}
	if err != nil {
		return shop.Shop{}, fmt.Errorf("find the owner of a shop: %w", err)
	}
	var result shop.Shop
	err = p.inOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		before, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM shops WHERE shop_id = $1 FOR UPDATE`, shopID))
		if err != nil {
			return err
		}
		after := before
		if err := apply(&after); err != nil {
			return err
		}
		if expectedVersion != nil && *expectedVersion != before.Version {
			return ErrVersion
		}
		result = before
		if after == before {
			return nil
		}
		after.Version = before.Version + 1
		after.UpdatedAt = now()
		if _, err := tx.Exec(ctx, `UPDATE shops SET name = $2, slug = $3, closed_by_owner = $4, suspended = $5,
			suspend_reason = $6, province_code = $7, ward_code = $8, tagline = $9, banner_key = $10, theme = $11,
			version = $12, updated_at = $13, suspend_reason_code = $14 WHERE shop_id = $1`,
			shopID, after.Name, after.Slug, after.ClosedByOwner, after.Suspended, after.SuspendReason,
			after.Province, after.WardCode, after.Tagline, after.BannerKey, after.Theme, after.Version, after.UpdatedAt, after.SuspendCode); err != nil {
			return slugError(err)
		}
		result = after
		return p.announce(ctx, tx, after)
	})
	if err != nil {
		return shop.Shop{}, err
	}
	return result, nil
}

func (p *Postgres) announce(ctx context.Context, tx pgx.Tx, s shop.Shop) error {
	row, err := events.Changed(s)
	if err != nil {
		return err
	}
	return p.outbox.EnqueueTx(ctx, tx, row)
}

func slugError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "shops_slug_key" {
		return ErrSlugTaken
	}
	return err
}

type Cursor struct {
	CreatedAt time.Time
	ID        string
}

type StaffFilter struct {
	Query   string
	OwnerID string
	Status  shop.Status
	After   *Cursor
	Limit   int
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func staffQuery(f StaffFilter) (string, []any) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Query != "" {
		q := strings.ToLower(f.Query)
		where = append(where, "(lower(name) LIKE "+arg(likeEscaper.Replace(q)+"%")+" OR slug = "+arg(q)+")")
	}
	if f.OwnerID != "" {
		where = append(where, "owner_id = "+arg(f.OwnerID))
	}
	switch f.Status {
	case shop.StatusActive:
		where = append(where, "NOT suspended AND NOT closed_by_owner")
	case shop.StatusClosed:
		where = append(where, "NOT suspended AND closed_by_owner")
	case shop.StatusSuspended:
		where = append(where, "suspended")
	}
	if f.After != nil {
		where = append(where, "(created_at, shop_id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	q := "SELECT " + columns + " FROM shops"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	return q + " ORDER BY created_at DESC, shop_id DESC LIMIT " + arg(f.Limit), args
}

func (p *Postgres) ListForStaff(ctx context.Context, f StaffFilter) ([]shop.Shop, error) {
	q, args := staffQuery(f)
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list shops: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (shop.Shop, error) { return scan(row) })
}

func (p *Postgres) inTx(ctx context.Context, fn func(tx pgx.Tx) error) (err error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
