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
	var key *string
	if link.DedupeKey != "" {
		key = &link.DedupeKey
	}
	var stored *sharelink.ShareLink
	err = postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if link.CreatedBy != "" {
			if err := lockLiveUser(ctx, tx, r.tombstoneSecret, link.CreatedBy); err != nil {
				return err
			}
		}
		stored, err = scanShareLink(tx.QueryRow(ctx, `
			INSERT INTO share_links
				(short_code, target_type, target_id, utm, og_title, og_description, og_image_url, created_by, dedupe_key)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT DO NOTHING
			RETURNING `+shareLinkColumns,
			link.ShortCode, link.TargetType, link.TargetID, raw,
			link.OgTitle, link.OgDescription, link.OgImageURL, link.CreatedBy, key))
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		stored, err = scanShareLink(tx.QueryRow(ctx, `
			UPDATE share_links SET last_used_at = NOW() WHERE dedupe_key = $1
			RETURNING `+shareLinkColumns, key))
		return err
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
	return stored, nil
}

const shareLinkColumns = `short_code, target_type, target_id, utm, og_title, og_description, og_image_url, created_by, click_count, created_at`

func scanShareLink(row pgx.Row) (*sharelink.ShareLink, error) {
	var (
		link sharelink.ShareLink
		raw  []byte
	)
	if err := row.Scan(
		&link.ShortCode, &link.TargetType, &link.TargetID, &raw,
		&link.OgTitle, &link.OgDescription, &link.OgImageURL, &link.CreatedBy,
		&link.ClickCount, &link.CreatedAt,
	); err != nil {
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

func (r *PostgresShareLinkRepo) Resolve(ctx context.Context, shortCode string) (*sharelink.ShareLink, error) {
	link, err := scanShareLink(r.pool.QueryRow(ctx, `
		UPDATE share_links
		SET click_count = click_count + 1, last_used_at = NOW()
		WHERE short_code = $1
		RETURNING `+shareLinkColumns, shortCode))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, sharelink.ErrShareLinkNotFound
	}
	return link, err
}

func (r *PostgresShareLinkRepo) ListByCreator(ctx context.Context, userID string, limit, offset int) ([]*sharelink.ShareLink, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+shareLinkColumns+`
		FROM share_links WHERE created_by = $1 AND created_by <> ''
		ORDER BY created_at DESC, short_code
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*sharelink.ShareLink, error) { return scanShareLink(row) })
}

func (r *PostgresShareLinkRepo) Delete(ctx context.Context, userID, shortCode string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM share_links
		WHERE short_code = $1 AND created_by = $2 AND created_by <> '' AND target_type <> $3`, shortCode, userID, inviteShareTarget)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var invite bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM share_links WHERE short_code = $1 AND created_by = $2 AND created_by <> '')`,
		shortCode, userID).Scan(&invite); err != nil {
		return err
	}
	if invite {
		return sharelink.ErrInviteLink
	}
	return sharelink.ErrShareLinkNotFound
}

func (r *PostgresShareLinkRepo) PurgeUnused(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, PurgeUnusedShareLinksSQL(), before)
	return tag.RowsAffected(), err
}

func PurgeUnusedShareLinksSQL() string {
	return `DELETE FROM share_links WHERE created_by = '' AND target_type <> '` + inviteShareTarget + `' AND last_used_at < $1`
}
