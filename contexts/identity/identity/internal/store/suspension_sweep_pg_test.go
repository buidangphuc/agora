package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestLiftExpiredSuspensionsSweep(t *testing.T) {
	ctx := context.Background()
	e := pgEnv(t)
	repo, _ := e.users.(*store.PostgresUserRepository)
	var revoked []store.Session
	var suspended []store.StatusChange
	for id, until := range map[string]time.Time{"ue-due": enfNow.Add(-time.Second), "ue-later": enfNow.Add(time.Second), "ue-banned": enfNow.Add(-time.Hour)} {
		e.seedUser(ctx, t, id, id)
		if _, err := e.users.SetStatus(ctx, id, store.StatusSuspended, "scam", until, enfNow.Add(-48*time.Hour), revokeBuilder(&revoked), statusBuilder(&suspended)); err != nil {
			t.Fatal(err)
		}
	}
	due, err := repo.ListExpiredSuspensions(ctx, enfNow, store.DueSuspension{}, 1)
	if err != nil || len(due) != 1 || due[0].ID != "ue-banned" {
		t.Fatalf("first page = %+v, %v, want ue-banned", due, err)
	}
	next, err := repo.ListExpiredSuspensions(ctx, enfNow, due[0], 10)
	if err != nil || len(next) != 1 || next[0].ID != "ue-due" {
		t.Fatalf("second page = %+v, %v, want ue-due only", next, err)
	}
	if _, err := e.users.SetStatus(ctx, "ue-banned", store.StatusBanned, "scam", time.Time{}, enfNow, revokeBuilder(&revoked), statusBuilder(&suspended)); err != nil {
		t.Fatal(err)
	}

	before := len(e.outbox(t))
	var mu sync.Mutex
	var lifts []store.StatusChange
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for _, id := range []string{"ue-due", "ue-banned", "ue-later"} {
				var changes []store.StatusChange
				if _, err := repo.LiftExpiredSuspension(ctx, id, enfNow, statusBuilder(&changes)); err != nil {
					t.Error(err)
				}
				mu.Lock()
				lifts = append(lifts, changes...)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(lifts) != 1 || lifts[0].UserID != "ue-due" || len(e.outbox(t)) != before+1 {
		t.Fatalf("lifts = %+v with %d new events, want ue-due once", lifts, len(e.outbox(t))-before)
	}
	for id, want := range map[string]string{"ue-due": store.StatusActive, "ue-later": store.StatusSuspended, "ue-banned": store.StatusBanned} {
		if got := mustGet(t, e, id).Status; got != want {
			t.Errorf("%s = %s, want %s", id, got, want)
		}
	}
}
