package consumer_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
)

func TestLogsContainNoRawIdentifiers(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repo := fake.NewInMemoryReferralRepo()
	cfg := consumer.Config{RewardXU: 10000, LifetimeCap: 50, Now: func() time.Time { return t0 }, Logger: logger}
	e := &env{repo: repo, identity: consumer.NewIdentityHandler(repo, cfg), order: consumer.NewOrderHandler(repo, cfg), cfg: cfg}

	inviter, invitee, order := "user-alice-7f3a91", "user-bob-c04d22", "order-o1-9c2d5e"
	code, err := repo.CreateCode(context.Background(), inviter, "REFLOGCODE1")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.registered(t, "ev-1", invitee, code); err != nil {
		t.Fatal(err)
	}
	if err := e.completed(t, "oc-1", order, invitee, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := e.closed(t, "rc-1", order, false); err != nil {
		t.Fatal(err)
	}
	sweeper := referral.NewSweeper(repo,
		referral.WithConfig(referral.Config{RewardXU: 10000, DailyCap: 5, LifetimeCap: 50, RedeemMaxAccountAge: 168 * time.Hour, SweepInterval: time.Minute, CapLocation: time.UTC}),
		referral.WithClock(func() time.Time { return t0.Add(2 * time.Hour) }),
		referral.WithLogger(logger))
	if n, err := sweeper.Sweep(context.Background()); err != nil || n != 1 {
		t.Fatalf("sweep = %d, %v", n, err)
	}

	logs := buf.String()
	for _, raw := range []string{inviter, invitee, order, code} {
		if strings.Contains(logs, raw) {
			t.Errorf("logs contain the raw identifier %q", raw)
		}
	}
	if !strings.Contains(logs, "principal_fp") && !strings.Contains(logs, "key_fp") {
		t.Errorf("logs contain neither principal_fp nor key_fp:\n%s", logs)
	}
}

func TestErasureLogsNoRawUserID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	e := newEnv(t)
	e.cfg.Logger = logger
	user := "user-0a1b2c3d-raw-id"
	if err := e.erasure()(context.Background(), erasedRecord(t, "ev-1", user)); err != nil {
		t.Fatal(err)
	}
	failing := consumer.NewErasureHandler(failingRepo{ReferralRepository: e.repo, err: errors.New("database unavailable")}, e.cfg)
	if err := failing(context.Background(), erasedRecord(t, "ev-2", user)); err == nil || strings.Contains(err.Error(), user) {
		t.Fatalf("store failure = %v, want an error without the raw id", err)
	}
	if out := buf.String(); strings.Contains(out, user) || !strings.Contains(out, logx.PrincipalFP(user)) {
		t.Fatalf("log = %s, want the fingerprint and no raw user id", out)
	}
}
