package consent

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Checker interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type Config struct {
	Pool        *pgxpool.Pool
	Consent     Checker
	UserHMACKey string
}

type Stats struct {
	Errors uint64
}

type Sweeper struct {
	pool    *pgxpool.Pool
	consent Checker
	errors  atomic.Uint64
}

func New(c Config) *Sweeper { return &Sweeper{pool: c.Pool, consent: c.Consent} }

func (s *Sweeper) Stats() Stats { return Stats{Errors: s.errors.Load()} }

const covertSources = `('buyer_thumb', 'behaviour')`

func (s *Sweeper) SweepOnce(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT labeler_id FROM eval_labels WHERE source IN `+covertSources)
	if err != nil {
		s.errors.Add(1)
		return nil
	}
	var users []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			s.errors.Add(1)
			return nil
		}
		users = append(users, u)
	}
	rows.Close()
	if rows.Err() != nil {
		s.errors.Add(1)
		return nil
	}
	for _, u := range users {
		granted, err := s.consent.GetUserConsent(ctx, u)
		if err != nil {
			s.errors.Add(1)
			return nil
		}
		if granted {
			continue
		}
		if _, err := s.pool.Exec(ctx, `DELETE FROM eval_labels WHERE labeler_id = $1 AND source IN `+covertSources, u); err != nil {
			s.errors.Add(1)
			return nil
		}
	}
	return nil
}
