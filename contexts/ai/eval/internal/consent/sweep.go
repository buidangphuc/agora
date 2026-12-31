package consent

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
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
	key     []byte
	errors  atomic.Uint64
}

func New(c Config) *Sweeper {
	return &Sweeper{pool: c.Pool, consent: c.Consent, key: []byte(c.UserHMACKey)}
}

func (s *Sweeper) userHMAC(userID string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(userID))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Sweeper) Stats() Stats { return Stats{Errors: s.errors.Load()} }

var covertSources = []string{string(code.SourceBuyerThumb), string(code.SourceBehaviour)}

func (s *Sweeper) SweepOnce(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT labeler_id FROM eval_labels WHERE source = ANY($1)
UNION SELECT principal_id FROM eval_pending_feedback`, covertSources)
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
		if err := s.withdraw(ctx, u); err != nil {
			s.errors.Add(1)
			return nil
		}
	}
	return nil
}

func (s *Sweeper) withdraw(ctx context.Context, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM eval_labels WHERE labeler_id = $1 AND source = ANY($2)`, userID, covertSources); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM eval_pending_feedback WHERE principal_id = $1`, userID); err != nil {
		return err
	}
	uh := s.userHMAC(userID)
	if _, err := tx.Exec(ctx, `DELETE FROM eval_buyer_feedback WHERE user_hmac = $1`, uh); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM eval_behaviour WHERE user_hmac = $1`, uh); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
