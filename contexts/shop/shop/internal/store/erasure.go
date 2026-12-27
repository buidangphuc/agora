package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

func ownerHash(ownerID string) string {
	sum := sha256.Sum256([]byte(ownerID))
	return hex.EncodeToString(sum[:])
}

func (p *Postgres) inOwnerTx(ctx context.Context, ownerID string, fn func(tx pgx.Tx) error) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "shop-owner:"+ownerID); err != nil {
			return fmt.Errorf("lock owner: %w", err)
		}
		return fn(tx)
	})
}

func refuseErased(ctx context.Context, tx pgx.Tx, ownerID string) error {
	var erased bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erased_owners WHERE owner_hash = $1)`, ownerHash(ownerID)).Scan(&erased); err != nil {
		return fmt.Errorf("look up erased owner: %w", err)
	}
	if erased {
		return ErrOwnerErased
	}
	return nil
}

func (p *Postgres) WithLiveOwner(ctx context.Context, ownerID string, fn func(context.Context) error) error {
	return p.inOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		if err := refuseErased(ctx, tx, ownerID); err != nil {
			return err
		}
		return fn(ctx)
	})
}

func (p *Postgres) Erase(ctx context.Context, eventID, ownerID string) error {
	return p.inOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		at := now()
		tag, err := tx.Exec(ctx, `INSERT INTO processed_events (event_id, processed_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`, eventID, at)
		if err != nil {
			return fmt.Errorf("remember event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO erased_owners (owner_hash, erased_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`, ownerHash(ownerID), at); err != nil {
			return fmt.Errorf("mark erased owner: %w", err)
		}
		var shopID string
		err = tx.QueryRow(ctx, `DELETE FROM shops WHERE owner_id = $1 RETURNING shop_id`, ownerID).Scan(&shopID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("delete shop: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO image_deletions (shop_id, created_at, second_pass_at, next_attempt_at)
			VALUES ($1, $2, $3, $2)`, shopID, at, at.Add(shop.UploadLinkTTL)); err != nil {
			return fmt.Errorf("store image deletion: %w", err)
		}
		row, err := events.Erased(shopID, ownerID, at)
		if err != nil {
			return err
		}
		return p.outbox.EnqueueTx(ctx, tx, row)
	})
}

type ImageDeletion struct {
	ShopID       string
	CreatedAt    time.Time
	SecondPassAt time.Time
	Attempts     int
}

func (p *Postgres) DueImageDeletions(ctx context.Context, at time.Time, limit int) ([]ImageDeletion, error) {
	rows, err := p.pool.Query(ctx, `SELECT shop_id, created_at, second_pass_at, attempts FROM image_deletions
		WHERE next_attempt_at <= $1 ORDER BY next_attempt_at LIMIT $2`, at, limit)
	if err != nil {
		return nil, fmt.Errorf("list image deletions: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ImageDeletion])
}

func (p *Postgres) RetryImageDeletion(ctx context.Context, shopID string, next time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE image_deletions SET next_attempt_at = $2, attempts = attempts + 1 WHERE shop_id = $1`, shopID, next)
	return err
}

func (p *Postgres) ScheduleImageDeletion(ctx context.Context, shopID string, next time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE image_deletions SET next_attempt_at = $2 WHERE shop_id = $1`, shopID, next)
	return err
}

func (p *Postgres) DeleteImageDeletion(ctx context.Context, shopID string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM image_deletions WHERE shop_id = $1`, shopID)
	return err
}

func (p *Postgres) purge(ctx context.Context, sql string, before time.Time) (int, error) {
	tag, err := p.pool.Exec(ctx, sql, before)
	if err != nil {
		return 0, fmt.Errorf("purge: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (p *Postgres) PurgeErasedOwners(ctx context.Context, before time.Time) (int, error) {
	return p.purge(ctx, `DELETE FROM erased_owners WHERE erased_at < $1`, before)
}

func (p *Postgres) PurgeProcessedEvents(ctx context.Context, before time.Time) (int, error) {
	return p.purge(ctx, `DELETE FROM processed_events WHERE processed_at < $1`, before)
}
