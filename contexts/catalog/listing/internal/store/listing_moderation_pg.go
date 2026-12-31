package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
)

// moderateListing applies an admin decision iff the row is still in fromStatus
// with the updated_at the caller read; otherwise ErrStatusChanged.
func moderateListing(ctx context.Context, tx pgx.Tx, id string, fromStatus ListingStatus, loadedUpdatedAt time.Time, d ModerationUpdate) (Listing, error) {
	const sql = `UPDATE listings
		SET status = $4, moderation_reason_code = $5, moderation_note = $6, moderation_decided_at = $7, held_prior_status = $8, updated_at = now()
		WHERE id = $1 AND status = $2 AND updated_at = $3
		RETURNING ` + listingColumns
	var sellerID string
	if err := tx.QueryRow(ctx, `SELECT seller_id FROM listings WHERE id = $1`, id).Scan(&sellerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, ErrNotFound
		}
		return Listing{}, fmt.Errorf("read seller of listing %q: %w", id, err)
	}
	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return Listing{}, err
	}
	var prior *ListingStatus
	if d.ToStatus == StatusPublished {
		block, err := sellingBlock(ctx, tx, sellerID)
		if err != nil {
			return Listing{}, err
		}
		if block != "" {
			published := d.ToStatus
			prior, d.ToStatus, d.ReasonCode = &published, StatusHeld, block
		}
	}
	var out Listing
	row := tx.QueryRow(ctx, sql, id, fromStatus, loadedUpdatedAt, d.ToStatus, d.ReasonCode, d.Note, d.DecidedAt, prior)
	if err := scanListing(row, &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Listing{}, conditionalMiss(ctx, tx, id)
		}
		return Listing{}, fmt.Errorf("moderate listing %q: %w", id, err)
	}
	variants, err := loadVariants(ctx, tx, id)
	if err != nil {
		return Listing{}, err
	}
	out.Variants = variants
	return out, nil
}

const (
	moderationQueueFirstSQL = `SELECT ` + listingColumns + `
		FROM listings WHERE status = '` + string(StatusPendingReview) + `'
		ORDER BY submitted_at, id LIMIT $1`
	moderationQueueNextSQL = `SELECT ` + listingColumns + `
		FROM listings WHERE status = '` + string(StatusPendingReview) + `' AND (submitted_at, id) > ($2, $3)
		ORDER BY submitted_at, id LIMIT $1`
)

// ListModerationQueue returns pending_review listings, oldest submission first,
// keyset-paginated on (submitted_at, id). The cursor is opaque.
func (r *PostgresListingRepository) ListModerationQueue(ctx context.Context, cursor string, pageSize int32) (Page, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	var (
		rows pgx.Rows
		err  error
	)
	if cursor == "" {
		rows, err = r.pool.Query(ctx, moderationQueueFirstSQL, limit+1)
	} else {
		at, id, perr := ParseTimeCursor(cursor)
		if perr != nil {
			return Page{}, perr
		}
		rows, err = r.pool.Query(ctx, moderationQueueNextSQL, limit+1, at, id)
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
		next = EncodeTimeCursor(last.SubmittedAt, last.ID)
	}
	return Page{Items: items, NextCursor: next, Total: -1}, nil
}
