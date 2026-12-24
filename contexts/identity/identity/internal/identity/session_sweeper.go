package identity

import (
	"context"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const (
	defaultSweepBatchSize = 500
	mailRetention         = 24 * time.Hour
)

// SessionSweeperConfig controls retention windows and the sweep cadence.
type SessionSweeperConfig struct {
	SessionRetention      time.Duration
	LoginHistoryRetention time.Duration
	Interval              time.Duration
	BatchSize             int
}

// SweepResult holds the number of rows purged by one sweep.
type SweepResult struct {
	Sessions     int
	LoginEvents  int
	HandoffCodes int
	AccountMails int
	ResetTokens  int
}

type HandoffPurger interface {
	PurgeHandoffCodes(ctx context.Context, now time.Time, limit int) (int, error)
}

type MailPurger interface {
	PurgeAccountMails(ctx context.Context, before time.Time, limit int) (int, error)
	PurgeResetTokens(ctx context.Context, before time.Time, limit int) (int, error)
}

// SessionSweeper periodically purges ended sessions, old login history and expired one-time tokens.
type SessionSweeper struct {
	repo    store.SessionRepository
	cfg     SessionSweeperConfig
	logger  *slog.Logger
	handoff HandoffPurger
	mails   MailPurger
}

func (s *SessionSweeper) WithHandoffPurger(p HandoffPurger) *SessionSweeper {
	s.handoff = p
	return s
}

func (s *SessionSweeper) WithMailPurger(p MailPurger) *SessionSweeper {
	s.mails = p
	return s
}

func NewSessionSweeper(repo store.SessionRepository, cfg SessionSweeperConfig, logger *slog.Logger) *SessionSweeper {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultSweepBatchSize
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SessionSweeper{repo: repo, cfg: cfg, logger: logger}
}

// SweepOnce purges in batches until a short batch is returned. On error it returns the
// counts purged so far together with the error.
func (s *SessionSweeper) SweepOnce(ctx context.Context, now time.Time) (SweepResult, error) {
	var res SweepResult
	for {
		n, err := s.repo.PurgeSessions(ctx, now, s.cfg.SessionRetention, s.cfg.BatchSize)
		res.Sessions += n
		if err != nil {
			return res, err
		}
		if n < s.cfg.BatchSize {
			break
		}
	}
	cutoff := now.Add(-s.cfg.LoginHistoryRetention)
	for {
		n, err := s.repo.PurgeLoginHistory(ctx, cutoff, s.cfg.BatchSize)
		res.LoginEvents += n
		if err != nil {
			return res, err
		}
		if n < s.cfg.BatchSize {
			break
		}
	}
	if s.handoff != nil {
		for {
			n, err := s.handoff.PurgeHandoffCodes(ctx, now, s.cfg.BatchSize)
			res.HandoffCodes += n
			if err != nil {
				return res, err
			}
			if n < s.cfg.BatchSize {
				break
			}
		}
	}
	if s.mails != nil {
		before := now.Add(-mailRetention)
		if err := s.drain(ctx, before, &res.AccountMails, s.mails.PurgeAccountMails); err != nil {
			return res, err
		}
		if err := s.drain(ctx, before, &res.ResetTokens, s.mails.PurgeResetTokens); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (s *SessionSweeper) drain(ctx context.Context, before time.Time, total *int, purge func(context.Context, time.Time, int) (int, error)) error {
	for {
		n, err := purge(ctx, before, s.cfg.BatchSize)
		*total += n
		if err != nil || n < s.cfg.BatchSize {
			return err
		}
	}
}

// Tick runs one sweep. Failures are logged as warnings (counts only) and retried on the next tick,
// so it returns nil unless the sweep was cut short by ctx.
func (s *SessionSweeper) Tick(ctx context.Context) error {
	res, err := s.SweepOnce(ctx, time.Now())
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		s.logger.WarnContext(ctx, "session retention sweep failed; will retry",
			"sessions_purged", res.Sessions, "login_events_purged", res.LoginEvents)
	case res != SweepResult{}:
		s.logger.InfoContext(ctx, "session retention sweep done",
			"sessions_purged", res.Sessions, "login_events_purged", res.LoginEvents, "handoff_codes_purged", res.HandoffCodes,
			"account_mails_purged", res.AccountMails, "reset_tokens_purged", res.ResetTokens)
	}
	return nil
}
