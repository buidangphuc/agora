package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStorefrontRepository implements StorefrontRepository against pgxpool.
// The presentational fields live in a JSONB `config` column; seller_id and slug
// are their own columns (primary key / unique index).
type PostgresStorefrontRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresStorefrontRepository(pool *pgxpool.Pool) *PostgresStorefrontRepository {
	return &PostgresStorefrontRepository{pool: pool}
}

// storefrontConfig is the JSON shape stored in the storefronts.config column.
type storefrontConfig struct {
	BannerURL          string   `json:"banner_url,omitempty"`
	Tagline            string   `json:"tagline,omitempty"`
	FeaturedListingIDs []string `json:"featured_listing_ids,omitempty"`
	Theme              string   `json:"theme,omitempty"`
	DisplayName        string   `json:"display_name,omitempty"`
}

func encodeConfig(s Storefront) ([]byte, error) {
	return json.Marshal(storefrontConfig{
		BannerURL:          s.BannerURL,
		Tagline:            s.Tagline,
		FeaturedListingIDs: s.FeaturedListingIDs,
		Theme:              s.Theme,
		DisplayName:        s.DisplayName,
	})
}

// scanStorefront reads a (seller_id, slug, config, updated_at) row into s.
func scanStorefront(row pgx.Row, s *Storefront) error {
	var raw []byte
	if err := row.Scan(&s.SellerID, &s.Slug, &raw, &s.UpdatedAt); err != nil {
		return err
	}
	var cfg storefrontConfig
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return fmt.Errorf("decode storefront config for %q: %w", s.SellerID, err)
		}
	}
	s.BannerURL = cfg.BannerURL
	s.Tagline = cfg.Tagline
	s.FeaturedListingIDs = cfg.FeaturedListingIDs
	s.Theme = cfg.Theme
	s.DisplayName = cfg.DisplayName
	return nil
}

const storefrontColumns = `seller_id, slug, config, updated_at`

// Upsert inserts or replaces the seller's storefront. A slug already owned by a
// different seller trips the unique index and maps to ErrSlugTaken; an erased
// seller gets ErrSellerErased.
func (r *PostgresStorefrontRepository) Upsert(ctx context.Context, s Storefront) (Storefront, error) {
	cfg, err := encodeConfig(s)
	if err != nil {
		return Storefront{}, fmt.Errorf("encode storefront config: %w", err)
	}
	const q = `INSERT INTO storefronts (seller_id, slug, config, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (seller_id) DO UPDATE
		SET slug = EXCLUDED.slug, config = EXCLUDED.config, updated_at = now()
		RETURNING ` + storefrontColumns
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Storefront{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLiveSeller(ctx, tx, s.SellerID); err != nil {
		return Storefront{}, err
	}
	var out Storefront
	if err := scanStorefront(tx.QueryRow(ctx, q, s.SellerID, s.Slug, cfg), &out); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Storefront{}, ErrSlugTaken
		}
		return Storefront{}, fmt.Errorf("upsert storefront %q: %w", s.SellerID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Storefront{}, fmt.Errorf("commit tx: %w", err)
	}
	return out, nil
}

// GetBySeller loads a storefront by owner id, or ErrStorefrontNotFound.
func (r *PostgresStorefrontRepository) GetBySeller(ctx context.Context, sellerID string) (Storefront, error) {
	const q = `SELECT ` + storefrontColumns + ` FROM storefronts WHERE seller_id = $1`
	return r.getOne(ctx, q, sellerID)
}

// GetBySlug loads a storefront by its public slug, or ErrStorefrontNotFound.
func (r *PostgresStorefrontRepository) GetBySlug(ctx context.Context, slug string) (Storefront, error) {
	const q = `SELECT ` + storefrontColumns + ` FROM storefronts WHERE slug = $1`
	return r.getOne(ctx, q, slug)
}

// GetBySellers loads the storefronts for the given seller ids with a single
// query. Sellers without a storefront are simply absent from the result.
func (r *PostgresStorefrontRepository) GetBySellers(ctx context.Context, sellerIDs []string) ([]Storefront, error) {
	if len(sellerIDs) == 0 {
		return nil, nil
	}
	const q = `SELECT ` + storefrontColumns + ` FROM storefronts WHERE seller_id = ANY($1)`
	rows, err := r.pool.Query(ctx, q, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("batch get storefronts: %w", err)
	}
	defer rows.Close()
	out := make([]Storefront, 0, len(sellerIDs))
	for rows.Next() {
		var s Storefront
		if err := scanStorefront(rows, &s); err != nil {
			return nil, fmt.Errorf("batch get storefronts: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("batch get storefronts: %w", err)
	}
	return out, nil
}

func (r *PostgresStorefrontRepository) getOne(ctx context.Context, q, arg string) (Storefront, error) {
	var s Storefront
	if err := scanStorefront(r.pool.QueryRow(ctx, q, arg), &s); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Storefront{}, ErrStorefrontNotFound
		}
		return Storefront{}, fmt.Errorf("get storefront: %w", err)
	}
	return s, nil
}

// compile-time assertion that the Postgres store satisfies the port.
var _ StorefrontRepository = (*PostgresStorefrontRepository)(nil)
