package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type offerRow struct {
	price int64
	stock int32
}

// UpdateOffers applies the items of one listing of sellerID together or not at
// all, and stores the results under key in the same transaction, so a repeat
// returns them and changes nothing.
func (w *PgTxWriter) UpdateOffers(ctx context.Context, sellerID, key, listingID string, items []OfferItem, ev EnqueueFn) ([]OfferResult, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	status, reason, rows, err := lockOffers(ctx, tx, sellerID, listingID)
	if errors.Is(err, ErrNotFound) {
		return offerResults(items, nil, func(int) OfferStatus { return OfferNotFound }), nil
	}
	if err != nil {
		return nil, err
	}
	hash, err := offerHash(items)
	if err != nil {
		return nil, err
	}
	stored, storedHash, err := storedOfferResults(ctx, tx, sellerID, key, listingID)
	if err != nil {
		return nil, err
	}
	if storedHash != nil {
		if bytes.Equal(storedHash, hash) {
			return stored, nil
		}
		return offerResults(items, rows, func(int) OfferStatus { return OfferInvalid }), nil
	}

	results, err := w.writeOffers(ctx, tx, listingID, IsLockedStatus(status, reason), items, rows, ev)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(results)
	if err != nil {
		return nil, fmt.Errorf("encode offer results: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO offer_update_results (seller_id, idempotency_key, listing_id, request_hash, results)
		VALUES ($1, $2, $3, $4, $5)`, sellerID, key, listingID, hash, raw); err != nil {
		return nil, fmt.Errorf("store offer results of %q: %w", listingID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return results, nil
}

// lockOffers locks the listing before its variants, in the order of a reservation.
func lockOffers(ctx context.Context, tx pgx.Tx, sellerID, listingID string) (ListingStatus, string, map[string]offerRow, error) {
	var status ListingStatus
	var reason string
	var base offerRow
	err := tx.QueryRow(ctx, `SELECT status, moderation_reason_code, price, stock FROM listings WHERE id = $1 AND seller_id = $2 FOR UPDATE`, listingID, sellerID).
		Scan(&status, &reason, &base.price, &base.stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("lock listing %q: %w", listingID, err)
	}
	out := map[string]offerRow{"": base}
	rows, err := tx.Query(ctx, `SELECT id, price, stock FROM listing_variants WHERE listing_id = $1 ORDER BY id FOR UPDATE`, listingID)
	if err != nil {
		return "", "", nil, fmt.Errorf("lock variants of %q: %w", listingID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var v offerRow
		if err := rows.Scan(&id, &v.price, &v.stock); err != nil {
			return "", "", nil, fmt.Errorf("scan variant of %q: %w", listingID, err)
		}
		out[id] = v
	}
	if err := rows.Err(); err != nil {
		return "", "", nil, fmt.Errorf("lock variants of %q: %w", listingID, err)
	}
	return status, reason, out, nil
}

func storedOfferResults(ctx context.Context, tx pgx.Tx, sellerID, key, listingID string) ([]OfferResult, []byte, error) {
	var hash, raw []byte
	err := tx.QueryRow(ctx, `SELECT request_hash, results FROM offer_update_results
		WHERE seller_id = $1 AND idempotency_key = $2 AND listing_id = $3`, sellerID, key, listingID).Scan(&hash, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read offer results of %q: %w", listingID, err)
	}
	var out []OfferResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, nil, fmt.Errorf("decode offer results of %q: %w", listingID, err)
	}
	return out, hash, nil
}

func (w *PgTxWriter) writeOffers(ctx context.Context, tx pgx.Tx, listingID string, locked bool, items []OfferItem, rows map[string]offerRow, ev EnqueueFn) ([]OfferResult, error) {
	refused := make([]OfferStatus, len(items))
	for i, item := range items {
		refused[i] = refuseOffer(locked, item, rows)
	}
	if !slices.ContainsFunc(refused, func(s OfferStatus) bool { return s != "" }) {
		at, reason, err := applyOffers(ctx, tx, listingID, items)
		if err != nil {
			return nil, err
		}
		if reason == "" {
			return w.appliedOffers(ctx, tx, listingID, items, ev)
		}
		refused[at] = reason
	}
	return offerResults(items, rows, func(i int) OfferStatus {
		if refused[i] == "" {
			return OfferNotApplied
		}
		return refused[i]
	}), nil
}

func refuseOffer(locked bool, item OfferItem, rows map[string]offerRow) OfferStatus {
	row, known := rows[item.VariantID]
	switch {
	case locked:
		return OfferLocked
	case !known:
		return OfferNotFound
	case item.Invalid:
		return OfferInvalid
	case item.Price != nil && item.Price.Expected != row.price:
		return OfferConflict
	case item.Stock != nil && int64(row.stock)+int64(item.Stock.Delta) < 0:
		return OfferStockBelowZero
	}
	return ""
}

// applyOffers writes inside a savepoint. A stock over its limit undoes it and
// returns the index of that item with its reason.
func applyOffers(ctx context.Context, tx pgx.Tx, listingID string, items []OfferItem) (int, OfferStatus, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("savepoint: %w", err)
	}
	defer func() { _ = sp.Rollback(ctx) }()
	for i, item := range items {
		if err := applyOffer(ctx, sp, listingID, item); err != nil {
			if errors.Is(err, ErrStockOverflow) {
				return i, OfferInvalid, nil
			}
			return 0, "", err
		}
	}
	if slices.ContainsFunc(items, func(item OfferItem) bool { return item.Price != nil }) {
		if _, err := sp.Exec(ctx, `UPDATE listings SET updated_at = clock_timestamp() WHERE id = $1`, listingID); err != nil {
			return 0, "", fmt.Errorf("touch listing %q: %w", listingID, err)
		}
	}
	if err := sp.Commit(ctx); err != nil {
		return 0, "", fmt.Errorf("release savepoint: %w", err)
	}
	return 0, "", nil
}

func applyOffer(ctx context.Context, q DBTX, listingID string, item OfferItem) error {
	if item.Price != nil {
		sql, args := `UPDATE listings SET price = $2 WHERE id = $1`, []any{listingID, item.Price.Price}
		if item.VariantID != "" {
			sql = `UPDATE listing_variants SET price = $2, updated_at = clock_timestamp() WHERE listing_id = $1 AND id = $3`
			args = append(args, item.VariantID)
		}
		if _, err := q.Exec(ctx, sql, args...); err != nil {
			return fmt.Errorf("update price of %q: %w", listingID, err)
		}
	}
	if item.Stock == nil {
		return nil
	}
	if item.VariantID != "" {
		return applyVariantStockDelta(ctx, q, listingID, item.VariantID, item.Stock.Delta)
	}
	_, err := applyListingStockDelta(ctx, q, listingID, item.Stock.Delta)
	return err
}

func (w *PgTxWriter) appliedOffers(ctx context.Context, tx pgx.Tx, listingID string, items []OfferItem, ev EnqueueFn) ([]OfferResult, error) {
	var written Listing
	if err := scanListing(tx.QueryRow(ctx, `SELECT `+listingColumns+` FROM listings WHERE id = $1`, listingID), &written); err != nil {
		return nil, fmt.Errorf("read listing %q: %w", listingID, err)
	}
	variants, err := loadVariants(ctx, tx, listingID)
	if err != nil {
		return nil, err
	}
	written.Variants = variants
	row, err := ev(written)
	if err != nil {
		return nil, err
	}
	if err := w.outbox.EnqueueTx(ctx, tx, row); err != nil {
		return nil, err
	}
	now := map[string]offerRow{"": {price: written.Price, stock: written.Stock}}
	for _, v := range variants {
		now[v.ID] = offerRow{price: v.Price, stock: v.Stock}
	}
	return offerResults(items, now, func(int) OfferStatus { return OfferOK }), nil
}

func offerResults(items []OfferItem, rows map[string]offerRow, status func(int) OfferStatus) []OfferResult {
	out := make([]OfferResult, len(items))
	for i, item := range items {
		row := rows[item.VariantID]
		out[i] = OfferResult{VariantID: item.VariantID, Status: status(i), Price: row.price, Stock: row.stock}
	}
	return out
}

func offerHash(items []OfferItem) ([]byte, error) {
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("encode offer items: %w", err)
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

// PurgeOfferResults deletes stored results made before the cutoff.
func (r *PostgresListingRepository) PurgeOfferResults(ctx context.Context, before time.Time) (int, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM offer_update_results WHERE created_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("purge offer_update_results: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
