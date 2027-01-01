package reconcile_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

func (r *moneyRig) payoutTexts(p job.Period, open ...job.Subject) map[string]string {
	r.t.Helper()
	out := map[string]string{}
	for _, d := range r.find(p, open...) {
		if d.Rule == reconcile.RulePayoutEntry {
			out[d.ID] = d.Ours + " | " + d.Theirs
		}
	}
	return out
}

func lastHour() job.Period {
	return job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}
}

func (r *moneyRig) cameBack(id string, unclaimed bool) {
	r.t.Helper()
	r.payout(id, store.PayoutStatusCompleted)
	r.exec(`UPDATE payout_requests SET status = 20, failure = 'returned_by_bank', unclaimed = $2, updated_at = now() WHERE id = $1`, id, unclaimed)
}

func TestAWrongWayBackIsFound(t *testing.T) {
	r := newMoneyRig(t)
	back := func(id string) { r.write(books.PayoutBackBatch(id, "s", 10), true) }
	unclaimed := func(id string) { r.write(books.PayoutUnclaimedBatch(id, "s", 10), true) }

	r.cameBack("returned", false)
	back("returned")
	r.cameBack("kept-by-agora", true)
	unclaimed("kept-by-agora")
	r.cameBack("lost", false)
	r.cameBack("lost-unclaimed", true)
	r.cameBack("wrong-kind", true)
	back("wrong-kind")
	r.cameBack("too-little", false)
	r.write(books.PayoutBackBatch("too-little", "s", 7), true)
	r.cameBack("other-seller", false)
	r.write(books.PayoutBackBatch("other-seller", "x", 10), true)
	r.payout("paid-and-back", store.PayoutStatusCompleted)
	back("paid-and-back")
	r.payout("sent-and-back", store.PayoutStatusProcessing)
	back("sent-and-back")
	r.cameBack("to-adjustment", false)
	unclaimed("to-adjustment")
	r.cameBack("other-kind", false)
	relabelled := books.PayoutBackBatch("other-kind", "s", 10)
	relabelled.Kind = books.KindPayoutUnclaimed
	r.write(relabelled, true)
	r.payout("pending-right", store.PayoutStatusPending)
	r.payout("sent-right", store.PayoutStatusProcessing)
	r.payout("paid-right", store.PayoutStatusCompleted)
	r.payout("rejected-right", store.PayoutStatusRejected)
	r.payout("no-code", store.PayoutStatusCompleted)
	r.drop("payout:no-code")

	owner, err := pgx.Connect(t.Context(), r.db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(t.Context()) })
	if _, err := owner.Exec(t.Context(), `ALTER TABLE payout_requests DROP CONSTRAINT payout_requests_code_check`); err != nil {
		t.Fatal(err)
	}
	r.exec(`UPDATE payout_requests SET transfer_code = '' WHERE id = 'no-code'`)

	want := map[string]string{
		"lost":           "back to the seller: 10 | nothing came back",
		"lost-unclaimed": "back to Agora: 10 | nothing came back",
		"wrong-kind":     "back to Agora: 10 | payout_back of [{bank -10} {seller 10}]",
		"too-little":     "back to the seller: 10 | payout_back of [{bank -7} {seller 7}]",
		"other-seller":   "back to the seller: 10 | batch of another seller: [{bank -10} {seller 10}]",
		"paid-and-back":  "nothing came back | payout_back of [{bank -10} {seller 10}]",
		"no-code":        "payout of 10; a transfer code | no batch; none",
		"sent-and-back":  "nothing came back | payout_back of [{bank -10} {seller 10}]",
		"to-adjustment":  "back to the seller: 10 | payout_unclaimed of [{adjustment 10} {bank -10}]",
		"other-kind":     "back to the seller: 10 | payout_unclaimed of [{bank -10} {seller 10}]",
	}
	if got := r.payoutTexts(lastHour()); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("differences = %v, want %v", got, want)
	}
}

func TestAPayoutThatComesBackLaterIsComparedAgain(t *testing.T) {
	r := newMoneyRig(t)
	r.payout("old", store.PayoutStatusCompleted)
	r.exec(`UPDATE payout_requests SET created_at = now() - interval '60 days', resolved_at = now() - interval '59 days',
		updated_at = now() - interval '59 days' WHERE id = 'old'`)
	if got := r.payoutTexts(lastHour()); len(got) != 0 {
		t.Fatalf("an old payout is compared again: %v", got)
	}
	r.exec(`UPDATE payout_requests SET status = 20, failure = 'returned_by_bank', updated_at = now() WHERE id = 'old'`)
	want := map[string]string{"old": "back to the seller: 10 | nothing came back"}
	if got := r.payoutTexts(lastHour()); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("differences = %v, want %v", got, want)
	}
}

func TestTheTextOfAWrongPayoutStaysWhileItMoves(t *testing.T) {
	r := newMoneyRig(t)
	r.payout("p", store.PayoutStatusPending)
	r.shift("payout:p", books.Seller, books.Bank, 1)
	want := map[string]string{"p": "payout of 10 | batch of [{bank 11} {seller -11}]"}
	for _, step := range []string{
		`SELECT 1 FROM payout_requests WHERE id = 'p'`,
		`UPDATE payout_requests SET status = 2, transfer_code = 'AGR000000000001', approved_at = now() WHERE id = 'p'`,
		`UPDATE payout_requests SET status = 3, paid_at = now() WHERE id = 'p'`,
	} {
		r.exec(step)
		if got := r.payoutTexts(lastHour()); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("after %s: %v, want %v", step, got, want)
		}
	}
}
