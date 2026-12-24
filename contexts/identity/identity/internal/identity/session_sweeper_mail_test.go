package identity_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type fakeMailPurger struct {
	mails, tokens int
	failures      int
	before        []time.Time
}

func (f *fakeMailPurger) take(left *int, before time.Time, limit int) (int, error) {
	f.before = append(f.before, before)
	if f.failures > 0 {
		f.failures--
		return 0, errors.New("simulated db error for an@example.com")
	}
	n := min(*left, limit)
	*left -= n
	return n, nil
}

func (f *fakeMailPurger) PurgeAccountMails(_ context.Context, before time.Time, limit int) (int, error) {
	return f.take(&f.mails, before, limit)
}

func (f *fakeMailPurger) PurgeResetTokens(_ context.Context, before time.Time, limit int) (int, error) {
	return f.take(&f.tokens, before, limit)
}

func mailSweeper(p *fakeMailPurger, logger *slog.Logger) *identity.SessionSweeper {
	return identity.NewSessionSweeper(storetest.NewInMemorySessionRepository(), identity.SessionSweeperConfig{
		SessionRetention: sweepSessionRetention, LoginHistoryRetention: sweepHistoryRetention, Interval: time.Hour, BatchSize: 2,
	}, logger).WithMailPurger(p)
}

// Scenario: Account email: A sweep deletes old mails and reset tokens and keeps the others
func TestSweeperPurgesMailsInBatches(t *testing.T) {
	p := &fakeMailPurger{mails: 5, tokens: 3}
	res, err := mailSweeper(p, nil).SweepOnce(context.Background(), sweepNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.AccountMails != 5 || res.ResetTokens != 3 || len(p.before) != 5 {
		t.Fatalf("result %+v after %d calls, want 5 mails and 3 tokens in 5 calls", res, len(p.before))
	}
	for _, b := range p.before {
		if !b.Equal(sweepNow.Add(-24 * time.Hour)) {
			t.Fatalf("cutoff = %v, want 24 h before the sweep", b)
		}
	}
}

// Scenario: Account email: A failed mail purge does not stop the sweeper
func TestSweeperSurvivesAFailedMailPurge(t *testing.T) {
	var logs bytes.Buffer
	p := &fakeMailPurger{mails: 1, failures: 1}
	s := mailSweeper(p, slog.New(slog.NewTextHandler(&logs, nil)))
	for range 2 {
		if err := s.Tick(context.Background()); err != nil {
			t.Fatalf("Tick: %v", err)
		}
	}
	if p.mails != 0 {
		t.Fatal("the second tick did not purge the mail")
	}
	out := logs.String()
	if strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, "account_mails_purged=1") || strings.Contains(out, "example.com") {
		t.Fatalf("logs = %s", out)
	}
}
