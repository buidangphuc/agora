package retention

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

const (
	defaultBatchSize = 100
	abandonedMargin  = time.Hour
)

type abandonedGrants interface {
	ListAbandonedGrants(ctx context.Context, expiredBefore time.Time, afterKey string, limit int) ([]store.Grant, error)
	DeleteAbandonedGrant(ctx context.Context, key string) (bool, error)
}

type Config struct {
	Retention time.Duration
	Interval  time.Duration
	BatchSize int
}

type SweepResult struct{ Documents, AbandonedGrants int }

type Sweeper struct {
	pool   *pgxpool.Pool
	grants abandonedGrants
	objs   objects.Store
	cfg    Config
	logger *slog.Logger
}

func NewSweeper(pool *pgxpool.Pool, objs objects.Store, cfg Config, logger *slog.Logger) *Sweeper {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}
	return &Sweeper{pool: pool, grants: store.NewPostgresKycRepo(pool), objs: objs, cfg: cfg, logger: logger}
}

func (s *Sweeper) SweepOnce(ctx context.Context, now time.Time) (SweepResult, error) {
	cutoff := now.Add(-s.cfg.Retention)
	var res SweepResult
	var errs []error
	for {
		keys, err := s.due(ctx, cutoff)
		if err != nil {
			return res, errors.Join(append(errs, err)...)
		}
		if len(keys) == 0 {
			break
		}
		progressed := 0
		for _, k := range keys {
			if err := s.objs.Delete(ctx, k); err != nil {
				errs = append(errs, err)
				continue
			}
			if _, err := s.pool.Exec(ctx, `UPDATE kyc_documents SET deleted_at = $2 WHERE object_key = $1 AND deleted_at IS NULL`, k, now); err != nil {
				errs = append(errs, err)
				continue
			}
			progressed++
		}
		res.Documents += progressed
		if progressed == 0 || len(keys) < s.cfg.BatchSize {
			break
		}
	}
	abandoned, abandonedErrs := s.sweepAbandonedGrants(ctx, now)
	res.AbandonedGrants = abandoned
	errs = append(errs, abandonedErrs...)
	if len(errs) > 0 {
		s.logger.WarnContext(ctx, "kyc retention sweep incomplete", "failures", len(errs), "deleted", res.Documents, "abandoned_deleted", res.AbandonedGrants)
	}
	return res, errors.Join(errs...)
}

func (s *Sweeper) sweepAbandonedGrants(ctx context.Context, now time.Time) (int, []error) {
	cutoff := now.Add(-abandonedMargin)
	var errs []error
	deleted := 0
	after := ""
	for {
		grants, err := s.grants.ListAbandonedGrants(ctx, cutoff, after, s.cfg.BatchSize)
		if err != nil {
			return deleted, append(errs, err)
		}
		for _, g := range grants {
			after = g.ObjectKey
			if err := s.objs.Delete(ctx, g.ObjectKey); err != nil {
				errs = append(errs, err)
				continue
			}
			ok, err := s.grants.DeleteAbandonedGrant(ctx, g.ObjectKey)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if ok {
				deleted++
			}
		}
		if len(grants) < s.cfg.BatchSize {
			return deleted, errs
		}
	}
}

func (s *Sweeper) due(ctx context.Context, cutoff time.Time) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.object_key
		FROM kyc_documents d
		JOIN kyc_submissions s ON s.id = d.submission_id
		WHERE d.deleted_at IS NULL
		  AND ((s.status = $3 AND s.reviewed_at <= $1) OR s.superseded_at <= $1)
		ORDER BY d.object_key
		LIMIT $2`, cutoff, s.cfg.BatchSize, store.StatusRejected)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}
