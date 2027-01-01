package rpc_test

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestResolveDisputeSucceedsAfterAuditRecovers(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
	f.audit.err = errors.New("audit down")
	if _, err := f.rule(adminCtx(), id, stResolved, rulingBuyer); status.Code(err) != codes.Unavailable {
		t.Fatalf("ruling while audit is down = %v, want Unavailable", err)
	}
	if got := f.stored(t, id).Status; got != store.DisputeStatusInvestigating {
		t.Fatalf("status while audit is down = %v, want INVESTIGATING", got)
	}
	f.assertNoAuditNoFact(t)

	f.audit.err = nil
	res, err := f.rule(adminCtx(), id, stResolved, rulingBuyer)
	if err != nil {
		t.Fatalf("ruling after audit recovered: %v", err)
	}
	if d := res.GetDispute(); d.GetStatus() != stResolved || d.GetRuling() != rulingBuyer {
		t.Errorf("dispute = %v, want RESOLVED in favour of the buyer", d)
	}
	if _, err := f.rule(adminCtx(), id, stResolved, rulingBuyer); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("a second ruling = %v, want FailedPrecondition", err)
	}
	if evs := f.audit.generic; len(evs) != 1 || evs[0].Action != "dispute.resolve" || evs[0].TargetID != id {
		t.Errorf("audit events = %+v, want one dispute.resolve", evs)
	}
	if facts := f.repo.changes(); len(facts) != 1 || facts[0].GetReturnId() != "r-1" || facts[0].GetRuling() != rulingBuyer {
		t.Errorf("DisputeChanged facts = %v, want one for return r-1", facts)
	}
}
