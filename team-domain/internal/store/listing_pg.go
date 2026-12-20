package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/pagination"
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
	moderation_reason_code, moderation_note, screen_flags, moderation_decided_at, submitted_at, updated_at`

func scanListing(row pgx.Row, l *Listing) error {
	var decided, submitted *time.Time
	if err := row.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.Currency, &l.Status, &l.SellerID, &l.ImageKeys, &l.CategoryID, &l.Stock,
		&l.ModerationReasonCode, &l.ModerationNote, &l.ScreenFlags, &decided, &submitted, &l.UpdatedAt); err != nil {
		return err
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

// loadVariants reads a listing's variants over any DBTX (pool or tx).
func loadVariants(ctx context.Context, q DBTX, listingID string) ([]Variant, error) {
	const sql = `SELECT id, listing_id, name, sku, price, stock, image_url FROM listing_variants WHERE listing_id = $1 ORDER BY created_at, id`
	rows, err := q.Query(ctx, sql, listingID)
	if err != nil {
		return nil, fmt.Errorf("load variants for %q: %w", listingID, err)
	}
	defer rows.Close()

	var items []Variant
	for rows.Next() {
		var v Variant
		if err := rows.Scan(&v.ID, &v.ListingID, &v.Name, &v.SKU, &v.Price, &v.Stock, &v.ImageURL); err != nil {
			return nil, fmt.Errorf("scan variant: %w", err)
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

// List returns a keyset page ordered by id, optionally filtered by status.
func (r *PostgresListingRepository) List(ctx context.Context, cursor string, pageSize int32, status string) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	const q = `SELECT ` + listingColumns + `
		FROM listings
		WHERE ($1 = '' OR id > $1) AND ($3 = '' OR status = $3)
		ORDER BY id
		LIMIT $2`
	items, next, err := r.queryPage(ctx, q, cursor, limit, status)
	if err != nil {
		return Page{}, err
	}
	total, err := r.count(ctx, `SELECT count(*) FROM listings WHERE ($1 = '' OR status = $1)`, status)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: items, NextCursor: next, Total: total}, nil
}

// ListByOwner returns a keyset page of the owner's listings, narrowed by filter.
func (r *PostgresListingRepository) ListByOwner(ctx context.Context, ownerID string, filter ListingFilter, cursor string, pageSize int32) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	statuses := filter.Statuses
	if statuses == nil {
		statuses = []string{}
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

// queryPage runs a keyset query that takes (cursor, limit+1, arg) and returns the
// page items (dropping the probe row) + next cursor.
func (r *PostgresListingRepository) queryPage(ctx context.Context, q, cursor string, limit int, arg string) ([]Listing, string, error) {
	rows, err := r.pool.Query(ctx, q, cursor, limit+1, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list listings: %w", err)
	}
	defer rows.Close()

	items := make([]Listing, 0, limit)
	for rows.Next() {
		var l Listing
		if err := scanListing(rows, &l); err != nil {
			return nil, "", fmt.Errorf("scan listing: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate listings: %w", err)
	}

	var next string
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	return items, next, nil
}

// Create inserts a new listing and its variants, returning the stored row.
func (r *PostgresListingRepository) Create(ctx context.Context, l Listing) (Listing, error) {
	return createListing(ctx, r.pool, l)
}

// createListing inserts a listing + variants over any DBTX (pool or tx).
func createListing(ctx context.Context, q DBTX, l Listing) (Listing, error) {
	const sql = `INSERT INTO listings (id, title, description, price, currency, status, seller_id, image_keys, category_id, stock, screen_flags, submitted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING ` + listingColumns
	var out Listing
	imageKeys := l.ImageKeys
	if imageKeys == nil {
		imageKeys = []string{}
	}
	flags := l.ScreenFlags
	if flags == nil {
		flags = []string{}
	}
	row := q.QueryRow(ctx, sql, l.ID, l.Title, l.Description, l.Price, l.Currency, l.Status, l.SellerID, imageKeys, l.CategoryID, l.Stock, flags, nullTime(l.SubmittedAt))
	if err := scanListing(row, &out); err != nil {
		return Listing{}, fmt.Errorf("create listing %q: %w", l.ID, err)
	}

	// Persist variants if any
	for _, v := range l.Variants {
		vID := v.ID
		if vID == "" {
			vID = uuid.NewString()
		}
		// clock_timestamp() (not the transaction's now()) gives each variant its own created_at,
		// so loadVariants can return them in the order the seller listed them.
		const vq = `INSERT INTO listing_variants (id, listing_id, name, sku, price, stock, image_url, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp(), clock_timestamp())`
		if _, err := q.Exec(ctx, vq, vID, l.ID, v.Name, v.SKU, v.Price, v.Stock, v.ImageURL); err != nil {
			return Listing{}, fmt.Errorf("create variant for listing %q: %w", l.ID, err)
		}
	}
	variants, err := loadVariants(ctx, q, l.ID)
	if err != nil {
		return Listing{}, err
	}
	out.Variants = variants
	return out, nil
}

// Update replaces an existing listing and its variants.
func (r *PostgresListingRepository) Update(ctx context.Context, l Listing) (Listing, error) {
	return updateListing(ctx, r.pool, l)
}

func updateListing(ctx context.Context, q DBTX, l Listing) (Listing, error) {
	// nil flags / zero submitted_at keep the stored values. When LoadedUpdatedAt
	// is set the write is conditional on the status and updated_at the caller
	// read, so a racing moderation decision is never overwritten.
	const sql = `UPDATE listings
		SET title = $2, description = $3, price = $4, currency = $5, status = $6, seller_id = $7, image_keys = $8, category_id = $9,
		    screen_flags = COALESCE($10, screen_flags), submitted_at = COALESCE($11, submitted_at), updated_at = now()
		WHERE id = $1 AND ($12::timestamptz IS NULL OR (status = $13 AND updated_at = $12))
		RETURNING ` + listingColumns
	var out Listing
	imageKeys := l.ImageKeys
	if imageKeys == nil {
		imageKeys = []string{}
	}
	var flags any
	if l.ScreenFlags != nil {
		flags = l.ScreenFlags
	}
	row := q.QueryRow(ctx, sql, l.ID, l.Title, l.Description, l.Price, l.Currency, l.Status, l.SellerID, imageKeys, l.CategoryID,
		flags, nullTime(l.SubmittedAt), nullTime(l.LoadedUpdatedAt), l.LoadedStatus)
	if err := scanListing(row, &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if !l.LoadedUpdatedAt.IsZero() {
				return Listing{}, conditionalMiss(ctx, q, l.ID)
			}
			return Listing{}, ErrNotFound
		}
		return Listing{}, fmt.Errorf("update listing %q: %w", l.ID, err)
	}

	if l.StockDelta != 0 {
		stock, err := applyListingStockDelta(ctx, q, l.ID, l.StockDelta)
		if err != nil {
			return Listing{}, err
		}
		out.Stock = stock
	}
	if err := syncVariants(ctx, q, l); err != nil {
		return Listing{}, err
	}

	variants, err := loadVariants(ctx, q, l.ID)
	if err != nil {
		return Listing{}, err
	}
	out.Variants = variants
	return out, nil
}

const maxStock = 2147483647

func classifyStockMiss(current int32, delta int32) error {
	if int64(current)+int64(delta) < 0 {
		return ErrStockBelowZero
	}
	return ErrStockOverflow
}

func applyListingStockDelta(ctx context.Context, q DBTX, listingID string, delta int32) (int32, error) {
	const upd = `UPDATE listings SET stock = (stock::bigint + $2::bigint)::int
		WHERE id = $1 AND stock::bigint + $2::bigint BETWEEN 0 AND 2147483647
		RETURNING stock`
	var stock int32
	err := q.QueryRow(ctx, upd, listingID, delta).Scan(&stock)
	if err == nil {
		return stock, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("apply stock delta to %q: %w", listingID, err)
	}
	var current int32
	if err := q.QueryRow(ctx, `SELECT stock FROM listings WHERE id = $1`, listingID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("read stock of %q: %w", listingID, err)
	}
	return 0, classifyStockMiss(current, delta)
}

func applyVariantStockDelta(ctx context.Context, q DBTX, listingID, variantID string, delta int32) error {
	const upd = `UPDATE listing_variants SET stock = (stock::bigint + $3::bigint)::int, updated_at = clock_timestamp()
		WHERE id = $1 AND listing_id = $2 AND stock::bigint + $3::bigint BETWEEN 0 AND 2147483647`
	tag, err := q.Exec(ctx, upd, variantID, listingID, delta)
	if err != nil {
		return fmt.Errorf("apply stock delta to variant %q: %w", variantID, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var current int32
	if err := q.QueryRow(ctx, `SELECT stock FROM listing_variants WHERE id = $1 AND listing_id = $2`, variantID, listingID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrVariantInvalid
		}
		return fmt.Errorf("read stock of variant %q: %w", variantID, err)
	}
	return classifyStockMiss(current, delta)
}

func syncVariants(ctx context.Context, q DBTX, l Listing) error {
	rows, err := q.Query(ctx, `SELECT id FROM listing_variants WHERE listing_id = $1 ORDER BY id FOR UPDATE`, l.ID)
	if err != nil {
		return fmt.Errorf("lock variants of %q: %w", l.ID, err)
	}
	stored := map[string]bool{}
	var storedIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("scan variant id: %w", err)
		}
		stored[id] = true
		storedIDs = append(storedIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("lock variants of %q: %w", l.ID, err)
	}

	kept := map[string]bool{}
	for _, v := range l.Variants {
		if v.ID == "" {
			continue
		}
		if !stored[v.ID] || kept[v.ID] {
			return ErrVariantInvalid
		}
		kept[v.ID] = true
	}
	seen := map[string]bool{}
	for _, d := range l.VariantStockDeltas {
		if !kept[d.VariantID] || seen[d.VariantID] {
			return ErrVariantInvalid
		}
		seen[d.VariantID] = true
	}

	var removed []string
	for _, id := range storedIDs {
		if !kept[id] {
			removed = append(removed, id)
		}
	}
	if len(removed) > 0 {
		var held bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reservations WHERE listing_id = $1 AND variant_id = ANY($2) AND status = 'active')`,
			l.ID, removed).Scan(&held); err != nil {
			return fmt.Errorf("check reservations of removed variants of %q: %w", l.ID, err)
		}
		if held {
			return ErrVariantReserved
		}
		if _, err := q.Exec(ctx, `DELETE FROM listing_variants WHERE listing_id = $1 AND id = ANY($2)`, l.ID, removed); err != nil {
			return fmt.Errorf("delete variants of %q: %w", l.ID, err)
		}
	}

	for _, v := range l.Variants {
		if v.ID == "" {
			// clock_timestamp() (not the transaction's now()) gives each variant its own created_at,
			// so loadVariants can return them in the order the seller listed them.
			const ins = `INSERT INTO listing_variants (id, listing_id, name, sku, price, stock, image_url, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp(), clock_timestamp())`
			if _, err := q.Exec(ctx, ins, uuid.NewString(), l.ID, v.Name, v.SKU, v.Price, v.Stock, v.ImageURL); err != nil {
				return fmt.Errorf("insert variant for %q: %w", l.ID, err)
			}
			continue
		}
		const upd = `UPDATE listing_variants SET name = $3, sku = $4, price = $5, image_url = $6, updated_at = clock_timestamp()
			WHERE id = $1 AND listing_id = $2`
		if _, err := q.Exec(ctx, upd, v.ID, l.ID, v.Name, v.SKU, v.Price, v.ImageURL); err != nil {
			return fmt.Errorf("update variant %q: %w", v.ID, err)
		}
	}

	for _, d := range l.VariantStockDeltas {
		if d.Delta == 0 {
			continue
		}
		if err := applyVariantStockDelta(ctx, q, l.ID, d.VariantID, d.Delta); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes a listing, returning the deleted row or ErrNotFound.
func (r *PostgresListingRepository) Delete(ctx context.Context, id string) (Listing, error) {
	return deleteListing(ctx, r.pool, id)
}

// deleteListing removes a listing over any DBTX (pool or tx).
func deleteListing(ctx context.Context, q DBTX, id string) (Listing, error) {
	const sql = `DELETE FROM listings WHERE id = $1 RETURNING ` + listingColumns
	var out Listing
	if err := scanListing(q.QueryRow(ctx, sql, id), &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, ErrNotFound
		}
		return Listing{}, fmt.Errorf("delete listing %q: %w", id, err)
	}
	return out, nil
}

// decrementStock subtracts quantity iff enough stock remains (the conditional
// UPDATE is the oversell guard). ErrNotFound / ErrVariantNotFound when the row
// does not exist, ErrOutOfStock when it exists but has too little.
func decrementStock(ctx context.Context, q DBTX, listingID, variantID string, quantity int32) error {
	if variantID == "" {
		res, err := q.Exec(ctx, `UPDATE listings SET stock = stock - $1 WHERE id = $2 AND stock >= $1`, quantity, listingID)
		if err != nil {
			return fmt.Errorf("reserve base stock: %w", err)
		}
		if res.RowsAffected() == 0 {
			var ex bool
			_ = q.QueryRow(ctx, `SELECT true FROM listings WHERE id = $1`, listingID).Scan(&ex)
			if !ex {
				return ErrNotFound
			}
			return ErrOutOfStock
		}
		return nil
	}
	res, err := q.Exec(ctx, `UPDATE listing_variants SET stock = stock - $1 WHERE id = $2 AND listing_id = $3 AND stock >= $1`, quantity, variantID, listingID)
	if err != nil {
		return fmt.Errorf("reserve variant stock: %w", err)
	}
	if res.RowsAffected() == 0 {
		var ex bool
		_ = q.QueryRow(ctx, `SELECT true FROM listing_variants WHERE id = $1 AND listing_id = $2`, variantID, listingID).Scan(&ex)
		if !ex {
			return ErrVariantNotFound
		}
		return ErrOutOfStock
	}
	return nil
}

// ReserveStockIdempotent decrements stock and records a reservation keyed on
// reservationID, in ONE transaction so the two commit together.
//
// The reservation row is inserted FIRST with ON CONFLICT DO NOTHING, which makes
// the idempotency check race-free: two concurrent reserves of one id serialise on
// the row, and the loser sees the existing row instead of failing on the PK.
//   - existing row active/committed -> no-op success (no stock change);
//   - existing row released         -> ErrReservationReleased: the stock was given
//     back, so a "success" would let the caller place an order on stock it does
//     not hold; the caller must reserve under a new id.
//
// reservationID is required (ErrReservationIDRequired): there is no ledger-less
// decrement.
func (r *PostgresListingRepository) ReserveStockIdempotent(ctx context.Context, reservationID, listingID, variantID string, quantity int32, expiresAt time.Time) error {
	if quantity <= 0 {
		return errors.New("quantity must be positive")
	}
	if reservationID == "" {
		return ErrReservationIDRequired
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin reserve tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const ins = `INSERT INTO reservations (reservation_id, listing_id, variant_id, quantity, status, expires_at)
		VALUES ($1, $2, $3, $4, 'active', $5)
		ON CONFLICT (reservation_id) DO NOTHING`
	tag, err := tx.Exec(ctx, ins, reservationID, listingID, variantID, quantity, expiresAt)
	if err != nil {
		return fmt.Errorf("insert reservation %q: %w", reservationID, err)
	}
	if tag.RowsAffected() == 0 {
		var (
			st, gotListing, gotVariant string
			gotQty                     int32
		)
		if err := tx.QueryRow(ctx, `SELECT status, listing_id, variant_id, quantity FROM reservations WHERE reservation_id = $1`,
			reservationID).Scan(&st, &gotListing, &gotVariant, &gotQty); err != nil {
			return fmt.Errorf("lookup reservation %q: %w", reservationID, err)
		}
		if st == ReservationReleased {
			return ErrReservationReleased
		}
		if gotListing != listingID || gotVariant != variantID || gotQty != quantity {
			return ErrReservationMismatch
		}
		return nil // active or committed: idempotent success for an identical retry
	}
	lock := "FOR SHARE"
	if variantID == "" {
		lock = "FOR NO KEY UPDATE"
	}
	var listingStatus string
	switch err := tx.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1 `+lock, listingID).Scan(&listingStatus); {
	case errors.Is(err, pgx.ErrNoRows):
		// unknown listing: decrementStock reports it
	case err != nil:
		return fmt.Errorf("lookup listing status %q: %w", listingID, err)
	case listingStatus != "published":
		return ErrListingNotReservable // rolls the inserted reservation back
	}
	// New reservation: take the stock. A failure here (out of stock, unknown
	// listing) rolls the inserted row back with the tx.
	if err := decrementStock(ctx, tx, listingID, variantID, quantity); err != nil {
		return err
	}
	changes := stockChanges{}
	changes.add(listingID, variantID)
	if err := r.emitStockChanges(ctx, tx, changes); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit reserve tx: %w", err)
	}
	return nil
}

// SweepExpiredReservations restores stock for every active reservation past its
// TTL and marks it released, in one transaction (AD3 domain side). Rows are
// leased with FOR UPDATE SKIP LOCKED so concurrent sweepers never double-restore.
func (r *PostgresListingRepository) SweepExpiredReservations(ctx context.Context, now time.Time) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin sweep tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const sel = `SELECT reservation_id, listing_id, variant_id, quantity
		FROM reservations
		WHERE status = 'active' AND expires_at <= $1
		FOR UPDATE SKIP LOCKED`
	rows, err := tx.Query(ctx, sel, now)
	if err != nil {
		return 0, fmt.Errorf("select expired reservations: %w", err)
	}
	type expired struct {
		id, listingID, variantID string
		quantity                 int32
	}
	var batch []expired
	for rows.Next() {
		var e expired
		if err := rows.Scan(&e.id, &e.listingID, &e.variantID, &e.quantity); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan expired reservation: %w", err)
		}
		batch = append(batch, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate expired reservations: %w", err)
	}

	released := 0
	changes := stockChanges{}
	for _, e := range batch {
		// The row is locked (FOR UPDATE) and was 'active' in the SELECT; the status
		// guard keeps "released at most once" true even if that ever changed.
		tag, err := tx.Exec(ctx, `UPDATE reservations SET status = 'released', released_at = now() WHERE reservation_id = $1 AND status = 'active'`, e.id)
		if err != nil {
			return 0, fmt.Errorf("mark reservation %q released: %w", e.id, err)
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		released++
		// A since-deleted listing/variant is still marked released so the sweep
		// stays idempotent and never loops on it (and announces nothing).
		if err := incrementStock(ctx, tx, e.listingID, e.variantID, e.quantity); err != nil {
			if errors.Is(err, ErrNotFound) || errors.Is(err, ErrVariantNotFound) {
				continue
			}
			return 0, err
		}
		changes.add(e.listingID, e.variantID)
	}
	// One ListingStockChanged per affected listing (its final stock), same tx.
	if err := r.emitStockChanges(ctx, tx, changes); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit sweep tx: %w", err)
	}
	return released, nil
}

// incrementStock adds quantity to the listing's (or variant's) stock over any
// DBTX. ErrNotFound / ErrVariantNotFound when no row matched.
func incrementStock(ctx context.Context, q DBTX, listingID, variantID string, quantity int32) error {
	if variantID == "" {
		res, err := q.Exec(ctx, `UPDATE listings SET stock = stock + $1 WHERE id = $2`, quantity, listingID)
		if err != nil {
			return fmt.Errorf("restore base stock: %w", err)
		}
		if res.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	}
	res, err := q.Exec(ctx, `UPDATE listing_variants SET stock = stock + $1 WHERE id = $2 AND listing_id = $3`, quantity, variantID, listingID)
	if err != nil {
		return fmt.Errorf("restore variant stock: %w", err)
	}
	if res.RowsAffected() == 0 {
		return ErrVariantNotFound
	}
	return nil
}

// ReleaseReservation releases by reservation_id. ONE statement flips the state
// and returns what to restore, so two concurrent releases (or a release racing
// the sweep, which leases the same rows with FOR UPDATE) can never both restore:
// the loser re-evaluates the WHERE after the winner commits and updates zero
// rows. The stock restore runs in the same transaction. No caller-supplied
// quantity is involved.
func (r *PostgresListingRepository) ReleaseReservation(ctx context.Context, reservationID string) (ReleaseOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ReleaseNoOp, fmt.Errorf("begin release tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const upd = `UPDATE reservations SET status = 'released', released_at = now()
		WHERE reservation_id = $1 AND status IN ('active', 'committed')
		RETURNING listing_id, variant_id, quantity`
	var listingID, variantID string
	var quantity int32
	if err := tx.QueryRow(ctx, upd, reservationID).Scan(&listingID, &variantID, &quantity); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return ReleaseNoOp, fmt.Errorf("release reservation %q: %w", reservationID, err)
		}
		// Zero rows: already released/swept, or never existed.
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reservations WHERE reservation_id = $1)`, reservationID).Scan(&exists); err != nil {
			return ReleaseNoOp, fmt.Errorf("lookup reservation %q: %w", reservationID, err)
		}
		if exists {
			return ReleaseNoOp, nil
		}
		return ReleaseUnknown, nil
	}
	// A since-deleted listing/variant is still marked released (idempotent, like
	// the sweep); there is simply no stock to restore and nothing to announce.
	if err := incrementStock(ctx, tx, listingID, variantID, quantity); err != nil {
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrVariantNotFound) {
			return ReleaseNoOp, err
		}
	} else {
		changes := stockChanges{}
		changes.add(listingID, variantID)
		if err := r.emitStockChanges(ctx, tx, changes); err != nil {
			return ReleaseNoOp, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ReleaseNoOp, fmt.Errorf("commit release tx: %w", err)
	}
	return ReleaseApplied, nil
}

// CommitReservation moves an active reservation to committed in one guarded
// UPDATE. The WHERE clause requires status = 'active', the same predicate the
// sweep leases with FOR UPDATE, so a concurrent sweep and commit cannot both win:
// the loser re-evaluates the predicate after the winner commits. Zero rows is
// disambiguated by a follow-up read: committed -> idempotent success, released ->
// ErrReservationReleased, absent -> ErrReservationNotFound. No stock changes, so
// no outbox event is written.
func (r *PostgresListingRepository) CommitReservation(ctx context.Context, reservationID string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE reservations SET status = 'committed' WHERE reservation_id = $1 AND status = 'active'`, reservationID)
	if err != nil {
		return fmt.Errorf("commit reservation %q: %w", reservationID, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var st string
	if err := r.pool.QueryRow(ctx, `SELECT status FROM reservations WHERE reservation_id = $1`, reservationID).Scan(&st); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReservationNotFound
		}
		return fmt.Errorf("lookup reservation %q: %w", reservationID, err)
	}
	switch st {
	case ReservationCommitted:
		return nil
	case ReservationReleased:
		return ErrReservationReleased
	default:
		// 'active' here would mean the row moved backwards between the two
		// statements, which the lifecycle forbids; surface it rather than guess.
		return fmt.Errorf("commit reservation %q: unexpected status %q", reservationID, st)
	}
}

func (r *PostgresListingRepository) count(ctx context.Context, q, arg string) (int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, q, arg).Scan(&total); err != nil {
		return 0, fmt.Errorf("count listings: %w", err)
	}
	return total, nil
}

// compile-time assertion that the Postgres store satisfies the port.
var _ ListingRepository = (*PostgresListingRepository)(nil)

// conditionalMiss tells a vanished row (ErrNotFound) from a changed one
// (ErrStatusChanged) after a conditional write matched no row.
func conditionalMiss(ctx context.Context, q DBTX, id string) error {
	var one int
	if err := q.QueryRow(ctx, `SELECT 1 FROM listings WHERE id = $1`, id).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("check listing %q: %w", id, err)
	}
	return ErrStatusChanged
}

// moderateListing applies an admin decision iff the row is still in fromStatus
// with the updated_at the caller read; otherwise ErrStatusChanged.
func moderateListing(ctx context.Context, q DBTX, id, fromStatus string, loadedUpdatedAt time.Time, d ModerationUpdate) (Listing, error) {
	const sql = `UPDATE listings
		SET status = $4, moderation_reason_code = $5, moderation_note = $6, moderation_decided_at = $7, updated_at = now()
		WHERE id = $1 AND status = $2 AND updated_at = $3
		RETURNING ` + listingColumns
	var out Listing
	row := q.QueryRow(ctx, sql, id, fromStatus, loadedUpdatedAt, d.ToStatus, d.ReasonCode, d.Note, d.DecidedAt)
	if err := scanListing(row, &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, conditionalMiss(ctx, q, id)
		}
		return Listing{}, fmt.Errorf("moderate listing %q: %w", id, err)
	}
	variants, err := loadVariants(ctx, q, id)
	if err != nil {
		return Listing{}, err
	}
	out.Variants = variants
	return out, nil
}

// ListModerationQueue returns pending_review listings, oldest submission first,
// keyset-paginated on (submitted_at, id). The cursor is opaque.
func (r *PostgresListingRepository) ListModerationQueue(ctx context.Context, cursor string, pageSize int32) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	var (
		rows pgx.Rows
		err  error
	)
	if cursor == "" {
		rows, err = r.pool.Query(ctx, `SELECT `+listingColumns+`
			FROM listings WHERE status = 'pending_review'
			ORDER BY submitted_at, id LIMIT $1`, limit+1)
	} else {
		at, id, perr := parseQueueCursor(cursor)
		if perr != nil {
			return Page{}, perr
		}
		rows, err = r.pool.Query(ctx, `SELECT `+listingColumns+`
			FROM listings WHERE status = 'pending_review' AND (submitted_at, id) > ($2, $3)
			ORDER BY submitted_at, id LIMIT $1`, limit+1, at, id)
	}
	if err != nil {
		return Page{}, fmt.Errorf("list moderation queue: %w", err)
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
		return Page{}, fmt.Errorf("iterate moderation queue: %w", err)
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		next = last.SubmittedAt.UTC().Format(time.RFC3339Nano) + "|" + last.ID
	}
	return Page{Items: items, NextCursor: next, Total: -1}, nil
}

// ErrInvalidCursor: a moderation-queue cursor that this store did not issue.
var ErrInvalidCursor = errors.New("invalid cursor")

func parseQueueCursor(c string) (time.Time, string, error) {
	ts, id, ok := strings.Cut(c, "|")
	if !ok {
		return time.Time{}, "", ErrInvalidCursor
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}
	return at, id, nil
}

func (r *PostgresListingRepository) CountBySeller(ctx context.Context, sellerID string) (int64, error) {
	return countSeller(ctx, r.pool, sellerID)
}

func countSeller(ctx context.Context, q DBTX, sellerID string) (int64, error) {
	var n int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM listings WHERE seller_id = $1`, sellerID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count seller listings: %w", err)
	}
	return n, nil
}

func createListingCapped(ctx context.Context, tx pgx.Tx, l Listing, limit int64) (Listing, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "listing-cap:"+l.SellerID); err != nil {
		return Listing{}, fmt.Errorf("lock seller: %w", err)
	}
	if limit >= 0 {
		n, err := countSeller(ctx, tx, l.SellerID)
		if err != nil {
			return Listing{}, err
		}
		if n >= limit {
			return Listing{}, ErrListingCapReached
		}
	}
	return createListing(ctx, tx, l)
}

func (r *PostgresListingRepository) CreateCapped(ctx context.Context, l Listing, limit int64) (Listing, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Listing{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out, err := createListingCapped(ctx, tx, l, limit)
	if err != nil {
		return Listing{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Listing{}, fmt.Errorf("commit tx: %w", err)
	}
	return out, nil
}

func (w *PgTxWriter) CreateCappedTx(ctx context.Context, l Listing, limit int64, ev EnqueueFn) (Listing, error) {
	return w.run(ctx, ev, func(tx pgx.Tx) (Listing, error) { return createListingCapped(ctx, tx, l, limit) })
}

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
	const vq = `SELECT id, listing_id, name, sku, price, stock, image_url FROM listing_variants WHERE listing_id = ANY($1) ORDER BY created_at, id`
	vrows, err := r.pool.Query(ctx, vq, found)
	if err != nil {
		return nil, fmt.Errorf("load variants by ids: %w", err)
	}
	defer vrows.Close()
	for vrows.Next() {
		var v Variant
		if err := vrows.Scan(&v.ID, &v.ListingID, &v.Name, &v.SKU, &v.Price, &v.Stock, &v.ImageURL); err != nil {
			return nil, fmt.Errorf("scan variant: %w", err)
		}
		l := out[v.ListingID]
		l.Variants = append(l.Variants, v)
		out[v.ListingID] = l
	}
	return out, vrows.Err()
}
