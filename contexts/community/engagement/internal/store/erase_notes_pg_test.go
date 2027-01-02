package store_test

import (
	"context"
	"testing"
	"time"
)

func TestErasingAnAccountEmptiesTheStaffNotesAboutIt(t *testing.T) {
	pool := testPool(t)
	seedDispute(t, pool, "d-claim", victim, "someone", "RESOLVED")
	seedDispute(t, pool, "d-defend", "buyer", victim, "RESOLVED")
	seedDispute(t, pool, "d-other", "buyer", "someone", "RESOLVED")
	for listing, seller := range map[string]string{"mine": victim, "theirs": "someone"} {
		if err := eraser(t, pool).UpsertSellerListing(context.Background(), seller, listing, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for id, listing := range map[string]string{"rep-mine": "mine", "rep-theirs": "theirs"} {
		exec(t, pool, `INSERT INTO reports (id, target_type, target_id, reason_code, reporter_id, status, resolved_by, resolution_note)
			VALUES ($1,'LISTING',$2,'scam','buyer','ACTIONED','staff','about the seller')`, id, listing)
	}
	repo := eraser(t, pool)
	eraseOK(t, repo, victim)
	eraseOK(t, repo, victim)

	if n := countWhere(t, pool, "disputes", "id IN ('d-claim','d-defend') AND resolution = ''"); n != 2 {
		t.Errorf("%d of 2 dispute resolutions emptied", n)
	}
	if n := countWhere(t, pool, "disputes", "ruling <> 0 AND status = 'RESOLVED'"); n != 3 {
		t.Errorf("%d of 3 disputes keep ruling and state", n)
	}
	if n := countWhere(t, pool, "disputes", "id = 'd-other' AND resolution = 'admin text'"); n != 1 {
		t.Error("the resolution of another pair changed")
	}
	if n := countWhere(t, pool, "reports", "id = 'rep-mine' AND resolution_note = '' AND status = 'ACTIONED' AND resolved_by = 'staff' AND reason_code = 'scam'"); n != 1 {
		t.Error("the note about the erased seller's listing is not emptied, or its facts changed")
	}
	if n := countWhere(t, pool, "reports", "id = 'rep-theirs' AND resolution_note = 'about the seller'"); n != 1 {
		t.Error("the note about another seller changed")
	}
}
