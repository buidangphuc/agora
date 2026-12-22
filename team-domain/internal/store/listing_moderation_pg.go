package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/pagination"
)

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
