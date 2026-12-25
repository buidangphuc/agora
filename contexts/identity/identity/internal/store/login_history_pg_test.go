package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestRecordLoginRoundTripPostgres(t *testing.T) {
	ctx := t.Context()
	_, repo := refreshPG(t)
	failed := store.LoginEvent{UserID: "u-rf1", IP: "203.0.113.7", UserAgent: "Firefox/140", CreatedAt: purgeNow().Add(-time.Minute)}
	passed := store.LoginEvent{UserID: "u-rf1", IP: "2001:db8::1", UserAgent: "Safari/26", Success: true, CreatedAt: purgeNow()}
	for _, ev := range []*store.LoginEvent{&failed, &passed} {
		got, err := repo.RecordLogin(ctx, *ev)
		if err != nil {
			t.Fatalf("RecordLogin: %v", err)
		}
		if got.ID == "" {
			t.Fatal("RecordLogin gave no id")
		}
		ev.ID = got.ID
	}

	got, total, err := repo.ListLoginHistory(ctx, "u-rf1", 10, 0)
	if err != nil || total != 2 || len(got) != 2 {
		t.Fatalf("history of u-rf1 = %+v total %d, %v, want 2 rows", got, total, err)
	}
	for i, want := range []store.LoginEvent{passed, failed} {
		if !got[i].CreatedAt.Equal(want.CreatedAt) {
			t.Errorf("row %d created at %v, want %v", i, got[i].CreatedAt, want.CreatedAt)
		}
		got[i].CreatedAt = want.CreatedAt
		if got[i] != want {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want)
		}
	}
	other, total, err := repo.ListLoginHistory(ctx, "u-rf2", 10, 0)
	if err != nil || total != 0 || len(other) != 0 {
		t.Errorf("history of u-rf2 = %+v total %d, %v, want none", other, total, err)
	}
}
