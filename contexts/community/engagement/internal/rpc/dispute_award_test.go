package rpc_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func (f *escFixture) award(ctx context.Context, id string, st engagementv1.DisputeStatus, ruling engagementv1.DisputeRuling, value int64) (*engagementv1.ResolveDisputeResponse, error) {
	return f.h.ResolveDispute(ctx, &engagementv1.ResolveDisputeRequest{
		DisputeId: id, Status: st, Ruling: ruling, AwardedValue: value, Resolution: "note",
	})
}

func (f *escFixture) investigating(t *testing.T, fixed bool) string {
	t.Helper()
	return f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating, AwardLimit: heldLimit, AwardFixed: fixed})
}

// Scenario: Dispute award: A part or the whole is awarded
func TestStaffAwardAPartOrTheWhole(t *testing.T) {
	for name, c := range map[string]struct {
		fixed bool
		value int64
	}{"one": {false, 1}, "a part": {false, 200000}, "the whole": {false, heldLimit}, "the fixed whole": {true, heldLimit}} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.investigating(t, c.fixed)
			res, err := f.award(adminCtxAs("adm-1"), id, stResolved, rulingBuyer, c.value)
			if err != nil {
				t.Fatalf("ResolveDispute: %v", err)
			}
			d := res.GetDispute()
			if d.GetAwardedValue() != c.value || d.GetAwardLimit() != heldLimit || d.GetAwardFixed() != c.fixed || d.GetVersion() != 2 {
				t.Fatalf("dispute = %v", d)
			}
			if got := f.stored(t, id).AwardedValue; got != c.value {
				t.Fatalf("stored award = %d", got)
			}
			if c := f.repo.changes(); len(c) != 1 || c[0].GetAwardedValue() != d.GetAwardedValue() {
				t.Fatalf("changes = %v", c)
			}
			if got := f.audit.generic[0].Metadata["awarded_value"]; got != strconv.FormatInt(c.value, 10) {
				t.Fatalf("audit awarded_value = %q", got)
			}
		})
	}
}

func assertAwardRefused(t *testing.T, f *escFixture, err error, id string, fixed bool) {
	t.Helper()
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
	meta := assertReason(t, err, "AWARD_INVALID").GetMetadata()
	if meta["award_limit"] != "429000" || meta["award_fixed"] != strconv.FormatBool(fixed) {
		t.Fatalf("metadata = %v", meta)
	}
	if d := f.stored(t, id); d.Status != store.DisputeStatusInvestigating || d.AwardedValue != 0 || d.Resolution != "" {
		t.Fatalf("dispute changed: %+v", d)
	}
	f.assertNoAuditNoFact(t)
}

// Scenario: Dispute award: An award outside its limits is refused
func TestAnAwardOutsideItsLimitsIsRefusedBeforeTheAudit(t *testing.T) {
	for name, c := range map[string]struct {
		fixed bool
		value int64
	}{"nothing": {false, 0}, "negative": {false, -1}, "above": {false, heldLimit + 1}, "a part of a fixed one": {true, 200000}} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			f.audit.err = errors.New("audit down")
			id := f.investigating(t, c.fixed)
			_, err := f.award(adminCtx(), id, stResolved, rulingBuyer, c.value)
			assertAwardRefused(t, f, err, id, c.fixed)
		})
	}
}

// Scenario: Dispute award: Only a ruling for the buyer awards
func TestOnlyARulingForTheBuyerAwards(t *testing.T) {
	for name, c := range map[string]struct {
		st     engagementv1.DisputeStatus
		ruling engagementv1.DisputeRuling
	}{"investigating": {stInvestigating, rulingNone}, "rejected": {stRejected, rulingNone}, "for the seller": {stResolved, rulingSeller}} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.investigating(t, false)
			_, err := f.award(adminCtx(), id, c.st, c.ruling, 1)
			assertAwardRefused(t, f, err, id, false)
		})
	}
}

// Scenario: Dispute award: A ruling does not wait for order
func TestARulingDoesNotCallOrder(t *testing.T) {
	f := newEscFixture(t)
	f.orders.err = errors.New("order down")
	f.holds.err = errors.New("order down")
	id := f.investigating(t, false)
	if _, err := f.award(adminCtx(), id, stResolved, rulingBuyer, heldLimit); err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if f.orders.calls != 0 || len(f.holds.calls) != 0 || len(f.repo.changes()) != 1 {
		t.Fatalf("orders = %d, holds = %v, changes = %v", f.orders.calls, f.holds.calls, f.repo.changes())
	}
}
