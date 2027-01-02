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
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
)

// DBTX is the subset of pgx used by the write path. Both *pgxpool.Pool and
// pgx.Tx satisfy it, so a repository write can run either directly on the pool
// (the plain methods) or inside a caller-owned transaction (the *Tx free
// functions), which is what the transactional outbox relies on: the listing
// write and the outbox INSERT share one pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresListingRepository implements ListingRepository against a real pgxpool.
type PostgresListingRepository struct {
	pool *pgxpool.Pool
	// outbox + stockEvent, when both set (WithStockEvents), make every real stock
	// change (reserve, release, sweep) enqueue a ListingStockChanged row INSIDE
	// the same transaction. Unset means no event.
	outbox     *outbox.Store
	stockEvent StockEventBuilder
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func NewPostgresListingRepository(pool *pgxpool.Pool) *PostgresListingRepository {
	return &PostgresListingRepository{pool: pool}
}

const listingColumns = `id, title, description, price, currency, status, seller_id, image_keys, category_id, stock,
	moderation_reason_code, moderation_note, screen_flags, moderation_decided_at, submitted_at, created_at, updated_at, shop_id,
	coalesce((SELECT province FROM shops_copy WHERE shops_copy.shop_id = listings.shop_id), ''),
	coalesce(brand_code, ''), brand_other, origin_country, coalesce(weight_grams, 0)`

func scanListing(row pgx.Row, l *Listing) error {
	var decided, submitted *time.Time
	var flags []string
	if err := row.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.Currency, &l.Status, &l.SellerID, &l.ImageKeys, &l.CategoryID, &l.Stock,
		&l.ModerationReasonCode, &l.ModerationNote, &flags, &decided, &submitted, &l.CreatedAt, &l.UpdatedAt, &l.ShopID, &l.ShipFrom,
		&l.BrandCode, &l.BrandOther, &l.OriginCountry, &l.WeightGrams); err != nil {
		return err
	}
	l.ScreenFlags = make([]ScreenFlag, 0, len(flags))
	for _, f := range flags {
		l.ScreenFlags = append(l.ScreenFlags, screenFlagOf(f))
	}
	l.ModerationDecidedAt, l.SubmittedAt = time.Time{}, time.Time{}
	if decided != nil {
		l.ModerationDecidedAt = *decided
	}
	if submitted != nil {
		l.SubmittedAt = *submitted
	}
	return nil
}

// nullTime maps the zero time to NULL.
func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// Get loads a single listing by id and its variants, mapping a miss to ErrNotFound.
func (r *PostgresListingRepository) Get(ctx context.Context, id string) (Listing, error) {
	const q = `SELECT ` + listingColumns + ` FROM listings WHERE id = $1`
	var l Listing
	if err := scanListing(r.pool.QueryRow(ctx, q, id), &l); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, ErrNotFound
		}
		return Listing{}, fmt.Errorf("get listing %q: %w", id, err)
	}
	variants, err := loadVariants(ctx, r.pool, id)
	if err != nil {
		return Listing{}, err
	}
	l.Variants = variants
	return l, nil
}

const variantColumns = `id, listing_id, name, sku, price, stock, image_url, options`

func scanVariant(row pgx.Row, v *Variant) error {
	return row.Scan(&v.ID, &v.ListingID, &v.Name, &v.SKU, &v.Price, &v.Stock, &v.ImageURL, &v.Options)
}

func storedOptions(options []VariantOption) []VariantOption {
	if options == nil {
		return []VariantOption{}
	}
	return options
}

// loadVariants reads a listing's variants over any DBTX (pool or tx).
func loadVariants(ctx context.Context, q DBTX, listingID string) ([]Variant, error) {
	const sql = `SELECT ` + variantColumns + ` FROM listing_variants WHERE listing_id = $1 ORDER BY created_at, id`
	rows, err := q.Query(ctx, sql, listingID)
	if err != nil {
		return nil, fmt.Errorf("load variants for %q: %w", listingID, err)
	}
	defer rows.Close()

	var items []Variant
	for rows.Next() {
		var v Variant
		if err := scanVariant(rows, &v); err != nil {
			return nil, fmt.Errorf("scan variant: %w", err)
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

// List returns a keyset page, newest first, optionally filtered by status.
func (r *PostgresListingRepository) List(ctx context.Context, cursor string, pageSize int32, status ListingStatus) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	var after any
	var afterID string
	if cursor != "" {
		at, id, err := ParseTimeCursor(cursor)
		if err != nil {
			return Page{}, err
		}
		after, afterID = at, id
	}
	const q = `SELECT ` + listingColumns + `
		FROM listings
		WHERE ($1 = '' OR status = $1) AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
		ORDER BY created_at DESC, id DESC
		LIMIT $4`
	rows, err := r.pool.Query(ctx, q, status, after, afterID, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("list listings: %w", err)
	}
	defer rows.Close()
	items := make([]Listing, 0, limit)
	for rows.Next() {
		var l Listing
		if err := scanListing(rows, &l); err != nil {
			return Page{}, fmt.Errorf("scan listing: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate listings: %w", err)
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		next = EncodeTimeCursor(last.CreatedAt, last.ID)
	}
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE ($1 = '' OR status = $1)`, status).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count listings: %w", err)
	}
	return Page{Items: items, NextCursor: next, Total: total}, nil
}

// ListByOwner returns a keyset page of the owner's listings, narrowed by filter.
func (r *PostgresListingRepository) ListByOwner(ctx context.Context, ownerID string, filter ListingFilter, cursor string, pageSize int32) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	statuses := filter.Statuses
	if statuses == nil {
		statuses = []ListingStatus{}
	}
	pattern := ""
	if filter.Query != "" {
		pattern = "%" + likeEscaper.Replace(filter.Query) + "%"
	}
	if cursor != "" {
		var known bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listings WHERE id = $1 AND seller_id = $2)`, cursor, ownerID).Scan(&known); err != nil {
			return Page{}, fmt.Errorf("check cursor: %w", err)
		}
		if !known {
			return Page{}, ErrInvalidCursor
		}
	}
	const where = `seller_id = $1 AND (cardinality($2::text[]) = 0 OR status = ANY($2::text[])) AND ($3 = '' OR title ILIKE $3)`
	const q = `SELECT ` + listingColumns + `
		FROM listings
		WHERE ` + where + ` AND ($4 = '' OR id > $4)
		ORDER BY id
		LIMIT $5`
	rows, err := r.pool.Query(ctx, q, ownerID, statuses, pattern, cursor, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("list listings: %w", err)
	}
	defer rows.Close()
	items := make([]Listing, 0, limit)
	for rows.Next() {
		var l Listing
		if err := scanListing(rows, &l); err != nil {
			return Page{}, fmt.Errorf("scan listing: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate listings: %w", err)
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE `+where, ownerID, statuses, pattern).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count listings: %w", err)
	}
	return Page{Items: items, NextCursor: next, Total: total}, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// compile-time assertion that the Postgres store satisfies the port.
var _ ListingRepository = (*PostgresListingRepository)(nil)

// GetByIDs loads the listings with the given ids, variants included, in two
// queries. Unknown ids are omitted from the result without error.
func (r *PostgresListingRepository) GetByIDs(ctx context.Context, ids []string) (map[string]Listing, error) {
	out := make(map[string]Listing, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	const q = `SELECT ` + listingColumns + ` FROM listings WHERE id = ANY($1)`
	rows, err := r.pool.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("get listings by ids: %w", err)
	}
	for rows.Next() {
		var l Listing
		if err := scanListing(rows, &l); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan listing: %w", err)
		}
		out[l.ID] = l
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get listings by ids: %w", err)
	}
	if len(out) == 0 {
		return out, nil
	}
	found := make([]string, 0, len(out))
	for id := range out {
		found = append(found, id)
	}
	const vq = `SELECT ` + variantColumns + ` FROM listing_variants WHERE listing_id = ANY($1) ORDER BY created_at, id`
	vrows, err := r.pool.Query(ctx, vq, found)
	if err != nil {
		return nil, fmt.Errorf("load variants by ids: %w", err)
	}
	defer vrows.Close()
	for vrows.Next() {
		var v Variant
		if err := scanVariant(vrows, &v); err != nil {
			return nil, fmt.Errorf("scan variant: %w", err)
		}
		l := out[v.ListingID]
		l.Variants = append(l.Variants, v)
		out[v.ListingID] = l
	}
	return out, vrows.Err()
}

// ErrInvalidCursor: a page cursor that this store did not issue.
var ErrInvalidCursor = errors.New("invalid cursor")
