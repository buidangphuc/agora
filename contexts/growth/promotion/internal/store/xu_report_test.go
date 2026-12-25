package store_test

import (
	"testing"
)

func TestTheXuReportMatchesTheEntries(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 10000, xuNow.AddDate(0, 0, -60))
	mustBookXu(t, pool, "u2", "rw-expired", 700, xuNow.AddDate(-1, 0, -2))
	if _, err := repo.Expire(t.Context(), xuNow); err != nil {
		t.Fatal(err)
	}
	mustHoldXu(t, repo, "c-old", "u1", xuNow.AddDate(0, 0, -31), share("o-old", 900))
	if err := repo.Bind(t.Context(), "c-old", xuNow.AddDate(0, 0, -31)); err != nil {
		t.Fatal(err)
	}
	mustHoldXu(t, repo, "c-placed", "u1", xuNow, share("o-placed", 1000))
	if err := repo.Bind(t.Context(), "c-placed", xuNow); err != nil {
		t.Fatal(err)
	}
	mustReturnXu(t, repo, "o-placed", "return:a", 300, xuNow)
	mustHoldXu(t, repo, "c-open", "u1", xuNow, share("o-open", 50))

	got, err := repo.Liability(t.Context(), xuNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Held != 50 || got.Spent != 1050 || got.Returned != 300 || got.Expired != 700 {
		t.Errorf("held %d, spent %d, returned %d, expired %d, want 50, 1050, 300 and 700", got.Held, got.Spent, got.Returned, got.Expired)
	}
	since := xuNow.AddDate(0, 0, -30)
	for kind, sum := range map[string]int64{"SPEND": got.Spent, "RETURN": got.Returned, "EXPIRE": got.Expired} {
		if entries := xuNumber(t, pool, `SELECT COALESCE(abs(sum(amount)), 0)::bigint FROM xu_entries WHERE kind = $1 AND created_at > $2`, kind, since); entries != sum {
			t.Errorf("%s: the report says %d, the entries %d", kind, sum, entries)
		}
	}
}
