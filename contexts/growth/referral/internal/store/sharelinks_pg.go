package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

type PostgresShareLinkRepo struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresShareLinkRepo(pool *pgxpool.Pool) *PostgresShareLinkRepo {
	return &PostgresShareLinkRepo{pool: pool}
}

func (r *PostgresShareLinkRepo) WithTombstoneSecret(secret string) *PostgresShareLinkRepo {
	r.tombstoneSecret = secret
	return r
}

func (r *PostgresShareLinkRepo) Create(ctx context.Context, link *sharelink.ShareLink) (*sharelink.ShareLink, error) {
	utm := link.UTM
	if utm == nil {
		utm = map[string]string{}
	}
	raw, err := json.Marshal(utm)
	if err != nil {
		return nil, err
	}
	const q = `
		INSERT INTO share_links
			(short_code, target_type, target_id, utm, og_title, og_description, og_image_url, created_by, click_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0, NOW())
		ON CONFLICT (short_code) DO NOTHING
		RETURNING created_at`
	var createdAt time.Time
	err = postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if link.CreatedBy != "" {
			if err := lockLiveUser(ctx, tx, r.tombstoneSecret, link.CreatedBy); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, q,
			link.ShortCode, link.TargetType, link.TargetID, raw,
			link.OgTitle, link.OgDescription, link.OgImageURL, link.CreatedBy,
		).Scan(&createdAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, sharelink.ErrShortCodeExists
	}
	if errors.Is(err, ErrUserErased) {
		return nil, sharelink.ErrUserErased
	}
	if err != nil {
		return nil, err
	}
	stored := *link
	stored.UTM = make(map[string]string, len(utm))
	for k, v := range utm {
		stored.UTM[k] = v
	}
	stored.ClickCount = 0
	stored.CreatedAt = createdAt
	return &stored, nil
}

func (r *PostgresShareLinkRepo) Resolve(ctx context.Context, shortCode string) (*sharelink.ShareLink, error) {
	const q = `
		UPDATE share_links
		SET click_count = click_count + 1
		WHERE short_code = $1
		RETURNING short_code, target_type, target_id, utm, og_title, og_description, og_image_url, created_by, click_count, created_at`
	var (
		link sharelink.ShareLink
		raw  []byte
	)
	err := r.pool.QueryRow(ctx, q, shortCode).Scan(
		&link.ShortCode, &link.TargetType, &link.TargetID, &raw,
		&link.OgTitle, &link.OgDescription, &link.OgImageURL, &link.CreatedBy,
		&link.ClickCount, &link.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, sharelink.ErrShareLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	link.UTM = map[string]string{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &link.UTM); err != nil {
			return nil, err
		}
	}
	return &link, nil
}
