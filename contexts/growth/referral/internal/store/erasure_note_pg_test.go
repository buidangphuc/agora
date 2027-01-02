package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestEraseUserEmptiesTheReviewNotesAboutThem(t *testing.T) {
	pool := schemaPool(t)
	for id, who := range map[string][3]string{
		"as-referrer": {"U", "a", "b"}, "as-referee": {"c", "U", "d"}, "as-seller": {"e", "f", "U"}, "other": {"g", "h", "i"},
	} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO referral_rewards
			(id, user_id, referee_id, seller_id, amount, reason, status, release_at, resolution, resolved_by, resolved_at, note)
			VALUES ($1, $2, $3, $4, 50, 'invitee_first_order', 'VOID', now(), 'VOID', 'staff', now(), 'same person')`, id, who[0], who[1], who[2]); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.NewPostgresReferralRepo(pool).EraseUser(context.Background(), "U"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_rewards WHERE id <> 'other' AND note = '' AND resolution = 'VOID' AND resolved_by = 'staff'`); n != 3 {
		t.Errorf("%d of 3 notes emptied with resolution and actor kept", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_rewards WHERE id = 'other' AND note = 'same person'`); n != 1 {
		t.Error("the note about another account changed")
	}
}
