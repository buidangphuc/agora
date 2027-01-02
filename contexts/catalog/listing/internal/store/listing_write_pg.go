package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Create inserts a new listing and its variants, returning the stored row.
func (r *PostgresListingRepository) Create(ctx context.Context, l Listing) (Listing, error) {
	return createListing(ctx, r.pool, l)
}

// createListing inserts a listing + variants over any DBTX (pool or tx).
func createListing(ctx context.Context, q DBTX, l Listing) (Listing, error) {
	const sql = `INSERT INTO listings (id, title, description, price, currency, status, seller_id, image_keys, category_id, stock, screen_flags, submitted_at, shop_id, brand_code, brand_other, origin_country, weight_grams)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, (SELECT shop_id FROM shops_copy WHERE owner_id = $7),
			NULLIF($13, ''), $14, $15, NULLIF($16::integer, 0))
		RETURNING ` + listingColumns
	var out Listing
	imageKeys := l.ImageKeys
	if imageKeys == nil {
		imageKeys = []string{}
	}
	row := q.QueryRow(ctx, sql, l.ID, l.Title, l.Description, l.Price, l.Currency, l.Status, l.SellerID, imageKeys, l.CategoryID, l.Stock, screenFlagTexts(l.ScreenFlags), nullTime(l.SubmittedAt),
		l.BrandCode, l.BrandOther, l.OriginCountry, l.WeightGrams)
	if err := scanListing(row, &out); err != nil {
		if lacksShop(err) {
			return Listing{}, ErrShopRequired
		}
		if unknownCategory(err) {
			return Listing{}, ErrCategoryUnknown
		}
		if unknownBrand(err) {
			return Listing{}, ErrBrandUnknown
		}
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
		const vq = `INSERT INTO listing_variants (id, listing_id, name, sku, price, stock, image_url, options, seller_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, (SELECT seller_id FROM listings WHERE id = $2), clock_timestamp(), clock_timestamp())`
		if _, err := q.Exec(ctx, vq, vID, l.ID, v.Name, v.SKU, v.Price, v.Stock, v.ImageURL, storedOptions(v.Options)); err != nil {
			return Listing{}, variantWriteError(v.SKU, fmt.Errorf("create variant for listing %q: %w", l.ID, err))
		}
	}
	variants, err := loadVariants(ctx, q, l.ID)
	if err != nil {
		return Listing{}, err
	}
	out.Variants = variants
	return out, nil
}

func unknownCategory(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == "listings_category_fk"
}

func unknownBrand(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == "listings_brand_code_fkey"
}

func variantWriteError(sku string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "listing_variants_seller_sku_key" {
		return &SKUTakenError{SKU: sku}
	}
	return err
}

func lacksShop(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23502" && pgErr.ColumnName == "shop_id"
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
		    held_prior_status = CASE WHEN $6 = $14 THEN held_prior_status END,
		    moderation_reason_code = CASE WHEN status = $14 AND $6 <> $14 THEN '' ELSE moderation_reason_code END,
		    screen_flags = COALESCE($10, screen_flags), submitted_at = COALESCE($11, submitted_at), updated_at = now(),
		    brand_code = NULLIF($15, ''), brand_other = $16, origin_country = $17, weight_grams = NULLIF($18::integer, 0)
		WHERE id = $1 AND ($12::timestamptz IS NULL OR (status = $13 AND updated_at = $12))
		RETURNING ` + listingColumns
	var out Listing
	imageKeys := l.ImageKeys
	if imageKeys == nil {
		imageKeys = []string{}
	}
	var flags any
	if l.ScreenFlags != nil {
		flags = screenFlagTexts(l.ScreenFlags)
	}
	row := q.QueryRow(ctx, sql, l.ID, l.Title, l.Description, l.Price, l.Currency, l.Status, l.SellerID, imageKeys, l.CategoryID,
		flags, nullTime(l.SubmittedAt), nullTime(l.LoadedUpdatedAt), l.LoadedStatus, StatusHeld,
		l.BrandCode, l.BrandOther, l.OriginCountry, l.WeightGrams)
	if err := scanListing(row, &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if !l.LoadedUpdatedAt.IsZero() {
				return Listing{}, conditionalMiss(ctx, q, l.ID)
			}
			return Listing{}, ErrNotFound
		}
		if unknownCategory(err) {
			return Listing{}, ErrCategoryUnknown
		}
		if unknownBrand(err) {
			return Listing{}, ErrBrandUnknown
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

const maxStock int64 = 2147483647

func classifyStockMiss(current int32, delta int32) error {
	if int64(current)+int64(delta) < 0 {
		return ErrStockBelowZero
	}
	return ErrStockOverflow
}

func applyListingStockDelta(ctx context.Context, q DBTX, listingID string, delta int32) (int32, error) {
	const upd = `UPDATE listings SET stock = (stock::bigint + $2::bigint)::int
		WHERE id = $1 AND stock::bigint + $2::bigint BETWEEN 0 AND $3 - (
			SELECT COALESCE(sum(r.quantity - (
				SELECT COALESCE(sum(x.quantity), 0) FROM reservation_returns x WHERE x.reservation_id = r.reservation_id)), 0)
			FROM reservations r WHERE r.listing_id = $1 AND r.variant_id = '' AND r.status <> $4)
		RETURNING stock`
	var stock int32
	err := q.QueryRow(ctx, upd, listingID, delta, maxStock, ReservationReleased).Scan(&stock)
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
		WHERE id = $1 AND listing_id = $2 AND stock::bigint + $3::bigint BETWEEN 0 AND $4 - (
			SELECT COALESCE(sum(r.quantity - (
				SELECT COALESCE(sum(x.quantity), 0) FROM reservation_returns x WHERE x.reservation_id = r.reservation_id)), 0)
			FROM reservations r WHERE r.listing_id = $2 AND r.variant_id = $1 AND r.status <> $5)`
	tag, err := q.Exec(ctx, upd, variantID, listingID, delta, maxStock, ReservationReleased)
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
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reservations WHERE listing_id = $1 AND variant_id = ANY($2) AND status = $3)`,
			l.ID, removed, ReservationActive).Scan(&held); err != nil {
			return fmt.Errorf("check reservations of removed variants of %q: %w", l.ID, err)
		}
		if held {
			return ErrVariantReserved
		}
		if _, err := q.Exec(ctx, `DELETE FROM listing_variants WHERE listing_id = $1 AND id = ANY($2)`, l.ID, removed); err != nil {
			return fmt.Errorf("delete variants of %q: %w", l.ID, err)
		}
	}

	if _, err := q.Exec(ctx, `UPDATE listing_variants SET sku = '' WHERE listing_id = $1 AND sku <> ''`, l.ID); err != nil {
		return fmt.Errorf("release skus of %q: %w", l.ID, err)
	}

	for _, v := range l.Variants {
		if v.ID == "" {
			// clock_timestamp() (not the transaction's now()) gives each variant its own created_at,
			// so loadVariants can return them in the order the seller listed them.
			const ins = `INSERT INTO listing_variants (id, listing_id, name, sku, price, stock, image_url, options, seller_id, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, (SELECT seller_id FROM listings WHERE id = $2), clock_timestamp(), clock_timestamp())`
			if _, err := q.Exec(ctx, ins, uuid.NewString(), l.ID, v.Name, v.SKU, v.Price, v.Stock, v.ImageURL, storedOptions(v.Options)); err != nil {
				return variantWriteError(v.SKU, fmt.Errorf("insert variant for %q: %w", l.ID, err))
			}
			continue
		}
		const upd = `UPDATE listing_variants SET name = $3, sku = $4, price = $5, image_url = $6, options = $7, updated_at = clock_timestamp()
			WHERE id = $1 AND listing_id = $2`
		if _, err := q.Exec(ctx, upd, v.ID, l.ID, v.Name, v.SKU, v.Price, v.ImageURL, storedOptions(v.Options)); err != nil {
			return variantWriteError(v.SKU, fmt.Errorf("update variant %q: %w", v.ID, err))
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

func deleteUnlockedListing(ctx context.Context, q DBTX, id string) (Listing, error) {
	const sql = `DELETE FROM listings WHERE id = $1
		AND status <> $3 AND NOT (status = $4 AND moderation_reason_code <> $2)
		RETURNING ` + listingColumns
	var out Listing
	if err := scanListing(q.QueryRow(ctx, sql, id, ReasonShopNotActive, StatusBanned, StatusHeld), &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, conditionalMiss(ctx, q, id)
		}
		return Listing{}, fmt.Errorf("delete listing %q: %w", id, err)
	}
	return out, nil
}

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
	if err := lockLiveSeller(ctx, tx, l.SellerID); err != nil {
		return Listing{}, err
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
	if err := requireShop(ctx, tx, l); err != nil {
		return Listing{}, err
	}
	return createListing(ctx, tx, l)
}

func requireShop(ctx context.Context, q DBTX, l Listing) error {
	found, err := hasShop(ctx, q, l.SellerID)
	if err != nil {
		return err
	}
	if !found {
		return ErrShopRequired
	}
	if l.RequireSelling || l.Status == StatusPublished {
		return requireSelling(ctx, q, l.SellerID)
	}
	return nil
}

func requireSelling(ctx context.Context, q DBTX, sellerID string) error {
	block, err := sellingBlock(ctx, q, sellerID)
	if err != nil {
		return err
	}
	if block != "" {
		return ErrShopNotSelling
	}
	return nil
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
