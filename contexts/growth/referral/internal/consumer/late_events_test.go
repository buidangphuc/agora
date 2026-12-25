package consumer_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/consumer"
)

func TestLateEventsOfAnErasedUserAreSkippedAndLoggedWithoutTheUser(t *testing.T) {
	var logs bytes.Buffer
	e := newEnv(t)
	e.cfg.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	e.identity = consumer.NewIdentityHandler(e.repo, e.cfg)
	e.order = consumer.NewOrderHandler(e.repo, e.cfg)
	if err := e.erasure()(context.Background(), erasedRecord(t, "er-1", "user-7f3a91")); err != nil {
		t.Fatal(err)
	}
	logs.Reset()

	if err := e.registered(t, "late-1", "user-7f3a91", ""); err != nil {
		t.Errorf("late registration = %v, want it skipped so that the offset moves on", err)
	}
	if err := e.completed(t, "late-2", "o1", "user-7f3a91", t0.Add(time.Hour)); err != nil {
		t.Errorf("late order = %v, want it skipped so that the offset moves on", err)
	}
	if _, account, ordered := e.hasIdentity("user-7f3a91"); account || ordered {
		t.Errorf("stored for the erased user: registration=%v first order=%v", account, ordered)
	}
	for _, want := range []string{typeUserRegistered, typeOrderCompleted} {
		if !strings.Contains(logs.String(), `"event of an erased user skipped","type":"`+want) {
			t.Errorf("logs have no skipped %s:\n%s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "user-7f3a91") {
		t.Errorf("logs hold the raw user id:\n%s", logs.String())
	}
}
