package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	rulingBuyer  = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
	rulingSeller = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR
	rulingNone   = engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED
)

type countingOrders struct {
	orders fakeOrders
	err    error
	calls  int
}

func (c *countingOrders) GetOrderParties(ctx context.Context, id string) (string, string, error) {
	c.calls++
	if c.err != nil {
		return "", "", c.err
	}
	return c.orders.GetOrderParties(ctx, id)
}

type returnInfo struct {
	orderID     string
	canEscalate bool
}

type holdCall struct{ returnID, orderID, disputeID, buyerID string }

type holdFake struct {
	orders  fakeOrders
	returns map[string]returnInfo
	err     error
	calls   []holdCall
}

const heldLimit = int64(429000)

func (h *holdFake) OpenDisputeHold(_ context.Context, returnID, orderID, disputeID, buyerID string) (string, int64, bool, error) {
	h.calls = append(h.calls, holdCall{returnID, orderID, disputeID, buyerID})
	if h.err != nil {
		return "", 0, false, h.err
	}
	info, ok := h.returns[returnID]
	if !ok || info.orderID != orderID || h.orders[orderID].buyer != buyerID {
		return "", 0, false, upstream.ErrReturnNotFound
	}
	if !info.canEscalate {
		return "", 0, false, upstream.ErrDisputeNotAllowed
	}
	return h.orders[orderID].seller, heldLimit, false, nil
}

func holdsOf(orders fakeOrders, returns ...string) *holdFake {
	h := &holdFake{orders: orders, returns: map[string]returnInfo{}}
	for orderID := range orders {
		for _, id := range returns {
			h.returns[id] = returnInfo{orderID: orderID, canEscalate: true}
		}
	}
	return h
}

type factRepo struct {
	*storetest.FakeDisputeRepository
}

func (f *factRepo) changes() []*engagementv1.DisputeChanged {
	var out []*engagementv1.DisputeChanged
	for _, e := range f.Events() {
		if e.GetPreviousStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_UNSPECIFIED {
			out = append(out, e)
		}
	}
	return out
}

type escFixture struct {
	h      *rpc.Handler
	repo   *factRepo
	audit  *auditSpy
	orders *countingOrders
	holds  *holdFake
}

func newEscFixture(t *testing.T) *escFixture {
	t.Helper()
	return newEscFixtureWith(t, uploadedPictures(t, "buyer-1", store.UploadPurposeEvidence, pictureKey))
}

func newEscFixtureWith(t *testing.T, pictures *engagement.Pictures) *escFixture {
	t.Helper()
	repo := &factRepo{FakeDisputeRepository: storetest.NewFakeDisputeRepository()}
	audit := &auditSpy{}
	orders := &countingOrders{orders: fakeOrders{
		"o-1": {buyer: "buyer-1", seller: "seller-1"},
		"o-2": {buyer: "buyer-2", seller: "seller-2"},
	}}
	holds := &holdFake{orders: orders.orders, returns: map[string]returnInfo{
		"r-1":     {orderID: "o-1", canEscalate: true},
		"r-no":    {orderID: "o-1"},
		"r-other": {orderID: "o-2", canEscalate: true},
	}}
	h := newHandler(t, deps{
		disputes: engagement.NewDisputeService(repo, holds, auditx.NewGate(audit, nil), nil).WithPictures(pictures),
		orders:   orders,
		options:  []rpc.Option{rpc.WithPictures(pictures)},
	})
	return &escFixture{h: h, repo: repo, audit: audit, orders: orders, holds: holds}
}

func (f *escFixture) seed(t *testing.T, d store.Dispute) string {
	t.Helper()
	if d.OrderID == "" {
		d.OrderID = "o-1"
	}
	if d.ClaimantID == "" {
		d.ClaimantID = "buyer-1"
	}
	if d.DefendantID == "" {
		d.DefendantID = "seller-1"
	}
	if d.Reason == "" {
		d.Reason = "r"
	}
	if d.AwardLimit == 0 {
		d.AwardLimit = heldLimit
	}
	got, err := f.repo.CreateDispute(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	return got.ID
}

func (f *escFixture) stored(t *testing.T, id string) store.Dispute {
	t.Helper()
	d, err := f.repo.GetDispute(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f *escFixture) create(ctx context.Context, orderID, returnID string) (*engagementv1.CreateDisputeResponse, error) {
	return f.h.CreateDispute(ctx, &engagementv1.CreateDisputeRequest{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderId: orderID, Reason: "broken", ReturnId: returnID})
}

func (f *escFixture) rule(ctx context.Context, id string, st engagementv1.DisputeStatus, ruling engagementv1.DisputeRuling) (*engagementv1.ResolveDisputeResponse, error) {
	var value int64
	if st == stResolved && ruling == rulingBuyer {
		value = heldLimit
	}
	return f.h.ResolveDispute(ctx, &engagementv1.ResolveDisputeRequest{DisputeId: id, Status: st, Ruling: ruling, AwardedValue: value, Resolution: "note"})
}

func (f *escFixture) assertNoAuditNoFact(t *testing.T) {
	t.Helper()
	if len(f.audit.generic) != 0 {
		t.Fatalf("no audit event expected, got %+v", f.audit.generic)
	}
	if len(f.repo.changes()) != 0 {
		t.Fatalf("no DisputeChanged expected, got %v", f.repo.changes())
	}
}

func (f *escFixture) disputesOfOrder(t *testing.T, orderID string) []store.Dispute {
	t.Helper()
	ds, err := f.repo.ListByOrder(context.Background(), orderID)
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

// Scenario: Dispute escalation: Buyer escalates a rejected return
func TestCreateDisputeEscalatesRejectedReturn(t *testing.T) {
	f := newEscFixture(t)
	res, err := f.create(userCtx("buyer-1"), "o-1", "r-1")
	if err != nil {
		t.Fatalf("CreateDispute: %v", err)
	}
	d := res.GetDispute()
	if d.GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN || d.GetReturnId() != "r-1" ||
		d.GetClaimantId() != "buyer-1" || d.GetDefendantId() != "seller-1" || d.GetOrderId() != "o-1" {
		t.Fatalf("unexpected dispute %v", d)
	}
	if len(f.holds.calls) != 1 || f.holds.calls[0] != (holdCall{"r-1", "o-1", d.GetId(), "buyer-1"}) {
		t.Fatalf("want exactly 1 hold of r-1 with the id of the dispute, got %v", f.holds.calls)
	}
	if got := f.stored(t, d.GetId()); got.ReturnID != "r-1" || got.Status != store.DisputeStatusOpen || got.AwardLimit != heldLimit || got.AwardFixed {
		t.Fatalf("stored = %+v", got)
	}
}

// Scenario: Dispute escalation: Return that cannot be escalated is refused
func TestCreateDisputeReturnNotEscalatable(t *testing.T) {
	f := newEscFixture(t)
	_, err := f.create(userCtx("buyer-1"), "o-1", "r-no")
	if got := status.Code(err); got != codes.FailedPrecondition {
		t.Fatalf("want FailedPrecondition, got %v", err)
	}
	assertReason(t, err, "DISPUTE_NOT_ALLOWED")
	if n := len(f.disputesOfOrder(t, "o-1")); n != 0 {
		t.Fatalf("no dispute may be stored, got %d", n)
	}
}

// Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
func TestCreateDisputeDuplicateOpenOnReturn(t *testing.T) {
	for _, st := range []store.DisputeStatus{store.DisputeStatusOpen, store.DisputeStatusInvestigating} {
		t.Run(string(st), func(t *testing.T) {
			f := newEscFixture(t)
			f.seed(t, store.Dispute{ReturnID: "r-1", Status: st})
			_, err := f.create(userCtx("buyer-1"), "o-1", "r-1")
			if got := status.Code(err); got != codes.AlreadyExists {
				t.Fatalf("want AlreadyExists, got %v", err)
			}
			assertReason(t, err, "DISPUTE_OPEN")
			if len(f.holds.calls) != 0 {
				t.Fatalf("an open dispute must hold nothing, got %v", f.holds.calls)
			}
			if n := len(f.disputesOfOrder(t, "o-1")); n != 1 {
				t.Fatalf("disputes for the return = %d, want 1", n)
			}
		})
	}
}

// Scenario: Dispute escalation: Unknown return or return of another order
func TestCreateDisputeReturnNotFoundOrWrongOrder(t *testing.T) {
	for name, rid := range map[string]string{"unknown return": "r-missing", "return of another order": "r-other"} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			_, err := f.create(userCtx("buyer-1"), "o-1", rid)
			if got := status.Code(err); got != codes.NotFound {
				t.Fatalf("want NotFound, got %v", err)
			}
			if n := len(f.disputesOfOrder(t, "o-1")); n != 0 {
				t.Fatalf("no dispute may be stored, got %d", n)
			}
		})
	}
}

// Scenario: Dispute escalation: Not the buyer of the order
func TestCreateDisputeReturnForeignOrderNoReturnRead(t *testing.T) {
	for name, disputed := range map[string]bool{"no dispute": false, "the buyer has an open one": true} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			if disputed {
				f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusOpen})
			}
			before := len(f.disputesOfOrder(t, "o-1"))
			_, err := f.create(userCtx("buyer-2"), "o-1", "r-1")
			if got := status.Code(err); got != codes.NotFound {
				t.Fatalf("want NotFound, got %v", err)
			}
			if len(f.holds.calls) != 1 || f.holds.calls[0].buyerID != "buyer-2" {
				t.Fatalf("order must be asked for the caller, got %v", f.holds.calls)
			}
			if n := len(f.disputesOfOrder(t, "o-1")); n != before {
				t.Fatalf("disputes = %d, want %d", n, before)
			}
		})
	}
}

// Scenario: Dispute escalation: The seller comes from order
func TestCreateDisputeTakesTheSellerFromOrder(t *testing.T) {
	f := newEscFixture(t)
	res, err := f.create(userCtx("buyer-1"), "o-1", "r-1")
	if err != nil {
		t.Fatalf("CreateDispute: %v", err)
	}
	if got := f.stored(t, res.GetDispute().GetId()).DefendantID; got != "seller-1" {
		t.Fatalf("stored defendant %q, want seller-1", got)
	}
}

// Scenario: Dispute escalation: A dispute needs a return
func TestCreateDisputeNeedsAReturn(t *testing.T) {
	f := newEscFixture(t)
	_, err := f.create(userCtx("buyer-1"), "o-1", "")
	if got := status.Code(err); got != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}
	if len(f.holds.calls) != 0 || len(f.disputesOfOrder(t, "o-1")) != 0 {
		t.Fatalf("holds = %v, want none and no dispute", f.holds.calls)
	}
}

func TestARefusedInputHoldsNothing(t *testing.T) {
	long := func(n int) string { return strings.Repeat("ă", n) }
	base := func() *engagementv1.CreateDisputeRequest {
		return &engagementv1.CreateDisputeRequest{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderId: "o-1", ReturnId: "r-1", Reason: "broken"}
	}
	for name, spoil := range map[string]func(r *engagementv1.CreateDisputeRequest){
		"no order":       func(r *engagementv1.CreateDisputeRequest) { r.OrderId = " " },
		"long return id": func(r *engagementv1.CreateDisputeRequest) { r.ReturnId = long(65) },
		"no reason":      func(r *engagementv1.CreateDisputeRequest) { r.Reason = "  " },
		"long reason":    func(r *engagementv1.CreateDisputeRequest) { r.Reason = long(1001) },
		"nul":            func(r *engagementv1.CreateDisputeRequest) { r.Reason = "a\x00b" },
		"too many links": func(r *engagementv1.CreateDisputeRequest) {
			r.EvidenceUrls = slices.Repeat([]string{"https://img.example/a.png"}, 11)
		},
		"bad link": func(r *engagementv1.CreateDisputeRequest) { r.EvidenceUrls = []string{"ftp://img.example/a.png"} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			req := base()
			spoil(req)
			_, err := f.h.CreateDispute(userCtx("buyer-1"), req)
			if got := status.Code(err); got != codes.InvalidArgument {
				t.Fatalf("want InvalidArgument, got %v", err)
			}
			if len(f.holds.calls) != 0 || len(f.disputesOfOrder(t, "o-1")) != 0 {
				t.Fatalf("holds = %v, want none and no dispute", f.holds.calls)
			}
		})
	}
}

// Scenario: Dispute escalation: A closed dispute leaves the decision to order
func TestOrderAloneDecidesWhetherAReturnIsDisputedAgain(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusRejected})
	if _, err := f.create(userCtx("buyer-1"), "o-1", "r-1"); err != nil {
		t.Fatalf("order holds: %v", err)
	}
	g := newEscFixture(t)
	g.seed(t, store.Dispute{ReturnID: "r-no", Status: store.DisputeStatusRejected})
	if _, err := g.create(userCtx("buyer-1"), "o-1", "r-no"); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("order refuses: %v", err)
	}
	if n, m := len(f.disputesOfOrder(t, "o-1")), len(g.disputesOfOrder(t, "o-1")); n != 2 || m != 1 {
		t.Fatalf("disputes = %d and %d, want 2 and 1", n, m)
	}
}

// Scenario: Dispute escalation: Order unavailable fails closed
func TestCreateDisputeReturnUpstreamUnavailable(t *testing.T) {
	f := newEscFixture(t)
	f.holds.err = upstream.ErrHoldUnavailable
	_, err := f.create(userCtx("buyer-1"), "o-1", "r-1")
	if got := status.Code(err); got != codes.Unavailable {
		t.Fatalf("want Unavailable, got %v", err)
	}
	if n := len(f.disputesOfOrder(t, "o-1")); n != 0 {
		t.Fatalf("no dispute may be stored, got %d", n)
	}
}

// Scenario: Dispute escalation: Anonymous caller cannot create a dispute
func TestCreateDisputeReturnAnonymousDenied(t *testing.T) {
	f := newEscFixture(t)
	for name, ctx := range map[string]context.Context{"anonymous": anonCtx(), "no principal": context.Background()} {
		_, err := f.create(ctx, "o-1", "r-1")
		if got := status.Code(err); got != codes.Unauthenticated {
			t.Fatalf("%s: want Unauthenticated, got %v", name, err)
		}
	}
	if len(f.holds.calls) != 0 || f.orders.calls != 0 {
		t.Fatalf("order must receive 0 calls, got holds=%v orders=%d", f.holds.calls, f.orders.calls)
	}
}

func assertReason(t *testing.T, err error, reason string) *errdetails.ErrorInfo {
	t.Helper()
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == reason && info.GetDomain() == "engagement" {
			return info
		}
	}
	t.Fatalf("no ErrorInfo %s in %v", reason, status.Convert(err).Details())
	return nil
}

// Scenario: Dispute escalation: GetDispute shows the link and the ruling
func TestGetDisputeCarriesReturnAndRuling(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusResolved, Ruling: rulingBuyer})
	for _, who := range []string{"buyer-1", "seller-1"} {
		res, err := f.h.GetDispute(userCtx(who), &engagementv1.GetDisputeRequest{DisputeId: id})
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		if res.GetDispute().GetReturnId() != "r-1" || res.GetDispute().GetRuling() != rulingBuyer {
			t.Fatalf("%s: dispute = %v", who, res.GetDispute())
		}
	}
}

// Scenario: Dispute escalation: Open dispute cannot be resolved directly
func TestResolveDisputeOpenToResolvedRefused(t *testing.T) {
	for name, ruling := range map[string]engagementv1.DisputeRuling{"without ruling": rulingNone, "with ruling": rulingBuyer} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen})
			_, err := f.rule(adminCtx(), id, stResolved, ruling)
			if got := status.Code(err); got != codes.FailedPrecondition {
				t.Fatalf("want FailedPrecondition, got %v", err)
			}
			if f.stored(t, id).Status != store.DisputeStatusOpen {
				t.Fatal("dispute must stay OPEN")
			}
			f.assertNoAuditNoFact(t)
		})
	}
}

// Scenario: Dispute escalation: Open dispute can be rejected as spam
func TestResolveDisputeOpenToRejectedAllowed(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen})
	res, err := f.rule(adminCtxAs("adm-1"), id, stRejected, rulingNone)
	if err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if res.GetDispute().GetStatus() != stRejected {
		t.Fatalf("status = %v", res.GetDispute().GetStatus())
	}
	if len(f.audit.generic) != 1 || f.audit.generic[0].Action != "dispute.resolve" {
		t.Fatalf("want exactly 1 dispute.resolve event, got %+v", f.audit.generic)
	}
	if len(f.repo.changes()) != 1 {
		t.Fatalf("want exactly 1 DisputeChanged, got %d", len(f.repo.changes()))
	}
	if fact := f.repo.changes()[0]; fact.GetStatus() != stRejected || fact.GetRuling() != rulingNone || fact.GetDisputeId() != id {
		t.Fatalf("fact = %v", fact)
	}
}

// Scenario: Dispute escalation: Closed dispute stays closed
func TestResolveDisputeClosedRefused(t *testing.T) {
	for _, closed := range []store.DisputeStatus{store.DisputeStatusResolved, store.DisputeStatusRejected} {
		for _, target := range []engagementv1.DisputeStatus{stInvestigating, stResolved, stRejected} {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{Status: closed, Resolution: "done"})
			ruling := rulingNone
			if target == stResolved {
				ruling = rulingBuyer
			}
			_, err := f.rule(adminCtx(), id, target, ruling)
			if got := status.Code(err); got != codes.FailedPrecondition {
				t.Fatalf("%s -> %v: want FailedPrecondition, got %v", closed, target, err)
			}
			if d := f.stored(t, id); d.Status != closed || d.Resolution != "done" {
				t.Fatalf("%s -> %v: dispute changed: %+v", closed, target, d)
			}
			f.assertNoAuditNoFact(t)
		}
	}
}

// Scenario: Dispute escalation: Return-linked resolution needs a ruling
func TestResolveReturnLinkedWithoutRulingInvalid(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
	for _, ruling := range []engagementv1.DisputeRuling{rulingNone, 7} {
		if _, err := f.rule(adminCtx(), id, stResolved, ruling); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("ruling %d: want InvalidArgument, got %v", ruling, err)
		}
	}
	if f.stored(t, id).Status != store.DisputeStatusInvestigating {
		t.Fatal("dispute must stay INVESTIGATING")
	}
	f.assertNoAuditNoFact(t)
}

// Scenario: Dispute escalation: Ruling on a non-resolving status is invalid
func TestResolveRulingWithNonResolvedStatusInvalid(t *testing.T) {
	cases := []struct {
		name   string
		from   store.DisputeStatus
		target engagementv1.DisputeStatus
	}{
		{"investigating from open", store.DisputeStatusOpen, stInvestigating},
		{"rejected from investigating", store.DisputeStatusInvestigating, stRejected},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: c.from})
			_, err := f.rule(adminCtx(), id, c.target, rulingBuyer)
			if got := status.Code(err); got != codes.InvalidArgument {
				t.Fatalf("want InvalidArgument, got %v", err)
			}
			if f.stored(t, id).Status != c.from {
				t.Fatal("dispute must be unchanged")
			}
			f.assertNoAuditNoFact(t)
		})
	}
}

// Scenario: Dispute escalation: Non-admin cannot rule
func TestResolveDisputeRulingNonAdminDenied(t *testing.T) {
	for _, c := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"claimant", userCtx("buyer-1"), codes.PermissionDenied},
		{"defendant", userCtx("seller-1"), codes.PermissionDenied},
		{"anonymous", anonCtx(), codes.Unauthenticated},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
			_, err := f.rule(c.ctx, id, stResolved, rulingBuyer)
			if got := status.Code(err); got != c.want {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if d := f.stored(t, id); d.Status != store.DisputeStatusInvestigating || d.Ruling != rulingNone {
				t.Fatalf("dispute changed: %+v", d)
			}
		})
	}
}

// Scenario: Dispute escalation: A refused ruling writes no audit event and no fact
func TestResolveDisputeDeniedWritesNoAuditNoFact(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
	for _, ctx := range []context.Context{userCtx("buyer-1"), userCtx("seller-1"), anonCtx()} {
		if _, err := f.rule(ctx, id, stResolved, rulingBuyer); err == nil {
			t.Fatal("non-admin ruling must be refused")
		}
	}
	f.assertNoAuditNoFact(t)
}

// Scenario: Dispute escalation: Buyer-favour ruling writes the audit event and one fact
func TestResolveDisputeBuyerFavourAuditAndEvent(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusOpen})
	if _, err := f.rule(adminCtxAs("adm-1"), id, stInvestigating, rulingNone); err != nil {
		t.Fatalf("investigate: %v", err)
	}
	f.audit.generic = nil
	before := time.Now().Add(-time.Minute)
	res, err := f.h.ResolveDispute(adminCtxAs("adm-1"), &engagementv1.ResolveDisputeRequest{
		DisputeId: id, Status: stResolved, Ruling: rulingBuyer, AwardedValue: 200000, Resolution: "note",
	})
	if err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if res.GetDispute().GetStatus() != stResolved || res.GetDispute().GetRuling() != rulingBuyer || res.GetDispute().GetReturnId() != "r-1" {
		t.Fatalf("response = %v", res.GetDispute())
	}
	if d := f.stored(t, id); d.Status != store.DisputeStatusResolved || d.Ruling != rulingBuyer {
		t.Fatalf("stored = %+v", d)
	}
	if len(f.audit.generic) != 1 {
		t.Fatalf("want exactly 1 audit event, got %+v", f.audit.generic)
	}
	ev := f.audit.generic[0]
	if ev.Action != "dispute.resolve" || ev.TargetID != id || ev.ActorID != "adm-1" ||
		ev.Metadata["ruling"] != "buyer_favour" || ev.Metadata["return_id"] != "r-1" || ev.Metadata["status"] != "resolved" || ev.Metadata["awarded_value"] != "200000" {
		t.Fatalf("event = %+v", ev)
	}
	if len(f.repo.changes()) != 2 {
		t.Fatalf("want 1 DisputeChanged of the investigation and 1 of the ruling, got %d", len(f.repo.changes()))
	}
	fact := f.repo.changes()[1]
	if fact.GetPreviousStatus() != stInvestigating || fact.GetAwardedValue() != 200000 || fact.GetWholeAward() || fact.GetVersion() != 3 {
		t.Fatalf("fact = %v", fact)
	}
	if fact.GetDisputeId() != id || fact.GetOrderId() != "o-1" || fact.GetReturnId() != "r-1" ||
		fact.GetStatus() != stResolved || fact.GetRuling() != rulingBuyer || fact.GetResolverId() != "adm-1" {
		t.Fatalf("fact = %v", fact)
	}
	if fact.GetChangedAt() == nil || fact.GetChangedAt().AsTime().Before(before) {
		t.Fatalf("changed_at not set: %v", fact.GetChangedAt())
	}
}

// Scenario: Dispute escalation: Rejected dispute carries no ruling
func TestResolveDisputeRejectedEventNoRuling(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
	if _, err := f.rule(adminCtx(), id, stRejected, rulingNone); err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if len(f.repo.changes()) != 1 {
		t.Fatalf("want exactly 1 DisputeChanged, got %d", len(f.repo.changes()))
	}
	if fact := f.repo.changes()[0]; fact.GetStatus() != stRejected || fact.GetRuling() != rulingNone {
		t.Fatalf("fact = %v", fact)
	}
}

// Scenario: Dispute escalation: Seller-favour ruling is announced
func TestResolveDisputeSellerFavourEvent(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusInvestigating})
	if _, err := f.rule(adminCtx(), id, stResolved, rulingSeller); err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if len(f.repo.changes()) != 1 || f.repo.changes()[0].GetRuling() != rulingSeller {
		t.Fatalf("facts = %v", f.repo.changes())
	}
	if f.audit.generic[0].Metadata["ruling"] != "seller_favour" {
		t.Fatalf("audit metadata = %v", f.audit.generic[0].Metadata)
	}
}

// Scenario: Dispute escalation: Open dispute moves to investigating
func TestResolveDisputeInvestigatingIsAnnounced(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", Status: store.DisputeStatusOpen})
	if _, err := f.rule(adminCtx(), id, stInvestigating, rulingNone); err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if c := f.repo.changes(); f.stored(t, id).Status != store.DisputeStatusInvestigating || len(c) != 1 || c[0].GetStatus() != stInvestigating || c[0].GetVersion() != 2 {
		t.Fatalf("status/facts wrong: %+v %v", f.stored(t, id), f.repo.changes())
	}
}

// Scenario: Dispute escalation: Buyer and seller list the order's disputes newest first
func TestListOrderDisputesPartiesNewestFirst(t *testing.T) {
	f := newEscFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older := f.seed(t, store.Dispute{Status: store.DisputeStatusRejected, CreatedAt: base})
	newer := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen, CreatedAt: base.Add(time.Hour)})
	f.seed(t, store.Dispute{OrderID: "o-2", ClaimantID: "buyer-2", DefendantID: "seller-2", CreatedAt: base})
	for _, who := range []string{"buyer-1", "seller-1"} {
		res, err := f.h.ListOrderDisputes(userCtx(who), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		ds := res.GetDisputes()
		if len(ds) != 2 || ds[0].GetId() != newer || ds[1].GetId() != older {
			t.Fatalf("%s: disputes = %v", who, ds)
		}
	}
}

// Scenario: Dispute escalation: Admin lists any order's disputes
func TestListOrderDisputesAdminNoUpstream(t *testing.T) {
	f := newEscFixture(t)
	f.orders.err = errors.New("order down")
	f.seed(t, store.Dispute{})
	res, err := f.h.ListOrderDisputes(adminCtx(), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if err != nil {
		t.Fatalf("ListOrderDisputes: %v", err)
	}
	if len(res.GetDisputes()) != 1 {
		t.Fatalf("disputes = %v", res.GetDisputes())
	}
	if f.orders.calls != 0 {
		t.Fatalf("order must receive 0 calls, got %d", f.orders.calls)
	}
}

// Scenario: Dispute escalation: Non-party is denied
func TestListOrderDisputesNonPartyDenied(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{})
	res, err := f.h.ListOrderDisputes(userCtx("stranger"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if got := status.Code(err); got != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
	if len(res.GetDisputes()) != 0 {
		t.Fatalf("no dispute may be returned, got %v", res.GetDisputes())
	}
}

// Scenario: Dispute escalation: Unknown order gives the same answer as a foreign order
func TestListOrderDisputesUnknownOrderDenied(t *testing.T) {
	f := newEscFixture(t)
	_, errUnknown := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-missing"})
	_, errForeign := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-2"})
	if status.Code(errUnknown) != codes.PermissionDenied || status.Code(errForeign) != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied for both, got %v / %v", errUnknown, errForeign)
	}
	if status.Convert(errUnknown).Message() != status.Convert(errForeign).Message() {
		t.Fatalf("messages differ: %q vs %q", status.Convert(errUnknown).Message(), status.Convert(errForeign).Message())
	}
}

// Scenario: Dispute escalation: Order without disputes lists empty
func TestListOrderDisputesEmpty(t *testing.T) {
	f := newEscFixture(t)
	res, err := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if err != nil {
		t.Fatalf("ListOrderDisputes: %v", err)
	}
	if len(res.GetDisputes()) != 0 {
		t.Fatalf("disputes = %v", res.GetDisputes())
	}
}

// Scenario: Dispute escalation: List needs an order id and a login
func TestListOrderDisputesValidationAndAnonymous(t *testing.T) {
	f := newEscFixture(t)
	if _, err := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty order id: want InvalidArgument, got %v", err)
	}
	for name, ctx := range map[string]context.Context{"anonymous": anonCtx(), "no principal": context.Background()} {
		if _, err := f.h.ListOrderDisputes(ctx, &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"}); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("%s: want Unauthenticated, got %v", name, err)
		}
	}
}

// Scenario: Dispute escalation: List without engagement read scope is denied
func TestListOrderDisputesMissingScopeDenied(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{})
	ctx := principalCtx("buyer-1", auth.TypeUser, "listing.read")
	res, err := f.h.ListOrderDisputes(ctx, &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if got := status.Code(err); got != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
	if len(res.GetDisputes()) != 0 || f.orders.calls != 0 {
		t.Fatalf("disputes=%v orderCalls=%d", res.GetDisputes(), f.orders.calls)
	}
}

// Scenario: Dispute escalation: Order down blocks a non-admin list
func TestListOrderDisputesUpstreamUnavailable(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{})
	f.orders.err = errors.New("connection refused")
	res, err := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if got := status.Code(err); got != codes.Unavailable {
		t.Fatalf("want Unavailable, got %v", err)
	}
	if len(res.GetDisputes()) != 0 {
		t.Fatalf("no dispute may be returned, got %v", res.GetDisputes())
	}
}

// Scenario: Dispute escalation: Listing writes no audit event
func TestListDisputesNotAudited(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{})
	if _, err := f.h.ListDisputes(adminCtx(), &engagementv1.ListDisputesRequest{}); err != nil {
		t.Fatalf("ListDisputes: %v", err)
	}
	if _, err := f.h.ListOrderDisputes(userCtx("buyer-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"}); err != nil {
		t.Fatalf("ListOrderDisputes: %v", err)
	}
	f.assertNoAuditNoFact(t)
}

// Scenario: Dispute escalation: Admin lists open disputes oldest first
func TestListDisputesAdminFiltersAndOrders(t *testing.T) {
	f := newEscFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen, CreatedAt: base.Add(3 * time.Hour)})
	a := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen, CreatedAt: base.Add(1 * time.Hour)})
	b := f.seed(t, store.Dispute{Status: store.DisputeStatusOpen, CreatedAt: base.Add(2 * time.Hour)})
	f.seed(t, store.Dispute{Status: store.DisputeStatusResolved, CreatedAt: base})
	res, err := f.h.ListDisputes(adminCtx(), &engagementv1.ListDisputesRequest{Status: engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN})
	if err != nil {
		t.Fatalf("ListDisputes: %v", err)
	}
	ds := res.GetDisputes()
	if len(ds) != 3 || ds[0].GetId() != a || ds[1].GetId() != b || ds[2].GetId() != c {
		t.Fatalf("disputes = %v", ds)
	}
	page, err := f.h.ListDisputes(adminCtx(), &engagementv1.ListDisputesRequest{
		Status: engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN, Page: &commonv1.PageRequest{PageSize: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.GetDisputes()) != 2 || page.GetPage().GetNextCursor() == "" {
		t.Fatalf("first page = %v", page)
	}
}

// Scenario: Dispute escalation: Non-admin and anonymous are refused
func TestListDisputesNonAdminDenied(t *testing.T) {
	f := newEscFixture(t)
	f.seed(t, store.Dispute{})
	for _, c := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"buyer", userCtx("buyer-1"), codes.PermissionDenied},
		{"seller", userCtx("seller-1"), codes.PermissionDenied},
		{"anonymous", anonCtx(), codes.Unauthenticated},
	} {
		res, err := f.h.ListDisputes(c.ctx, &engagementv1.ListDisputesRequest{})
		if got := status.Code(err); got != c.want {
			t.Fatalf("%s: want %v, got %v", c.name, c.want, err)
		}
		if len(res.GetDisputes()) != 0 {
			t.Fatalf("%s: no dispute may be returned", c.name)
		}
	}
}

// Scenario: Dispute and QA access: The seller reads the reason but no pictures or staff note
func TestTheSellerReadsTheReasonButNoPicturesOrStaffNote(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{
		ReturnID: "r-1", Status: store.DisputeStatusResolved, Ruling: rulingBuyer, AwardedValue: 200000, AwardLimit: heldLimit,
		Reason: "typed reason", EvidenceURLs: []string{"0f8fad5b-d9cb-469f-a165-70867728950e.jpg"}, Resolution: "typed resolution",
	})
	for name, c := range map[string]struct {
		ctx context.Context
		all bool
	}{
		"buyer":  {userCtx("buyer-1"), true},
		"staff":  {careMember(staffperm.DisputeView), true},
		"seller": {userCtx("seller-1"), false},
	} {
		got, err := f.h.GetDispute(c.ctx, &engagementv1.GetDisputeRequest{DisputeId: id})
		if err != nil {
			t.Fatalf("%s: GetDispute: %v", name, err)
		}
		list, err := f.h.ListOrderDisputes(c.ctx, &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
		if err != nil || len(list.GetDisputes()) != 1 {
			t.Fatalf("%s: ListOrderDisputes: %v %v", name, list, err)
		}
		for _, d := range []*engagementv1.Dispute{got.GetDispute(), list.GetDisputes()[0]} {
			if d.GetStatus() != stResolved || d.GetRuling() != rulingBuyer || d.GetAwardedValue() != 200000 || d.GetAwardLimit() != heldLimit {
				t.Fatalf("%s: dispute = %v", name, d)
			}
			whole := d.GetReason() == "typed reason" && len(d.GetEvidenceUrls()) == 1 && d.GetResolution() == "typed resolution"
			reasonOnly := d.GetReason() == "typed reason" && len(d.GetEvidenceUrls()) == 0 && d.GetResolution() == ""
			if (c.all && !whole) || (!c.all && !reasonOnly) {
				t.Fatalf("%s: typed fields = %v", name, d)
			}
		}
	}
}

type hangingRepo struct{ store.DisputeRepository }

func (hangingRepo) CreateDispute(ctx context.Context, _ store.Dispute) (store.Dispute, error) {
	<-ctx.Done()
	return store.Dispute{}, ctx.Err()
}

// Scenario: Dispute hold: A write that hangs is given up
func TestAWriteThatHangsIsGivenUp(t *testing.T) {
	var out bytes.Buffer
	holds := holdsOf(fakeOrders{"o-1": {buyer: "buyer-1", seller: "seller-1"}}, "r-1")
	svc := engagement.NewDisputeService(hangingRepo{storetest.NewFakeDisputeRepository()}, holds, permissiveGate(),
		slog.New(slog.NewTextHandler(&out, nil)))
	h := newHandler(t, deps{disputes: svc})
	answer := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := h.CreateDispute(userCtx("buyer-1"), &engagementv1.CreateDisputeRequest{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderId: "o-1", ReturnId: "r-1", Reason: "broken"})
		answer <- err
	}()
	select {
	case err := <-answer:
		if status.Code(err) != codes.DeadlineExceeded {
			t.Fatalf("err = %v, want DeadlineExceeded", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the write has no limit of its own")
	}
	if took := time.Since(start); took < 1900*time.Millisecond {
		t.Fatalf("gave up after %v, want 2s", took)
	}
	for _, want := range []string{"level=ERROR", "return_id=r-1", "dispute_id="} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log %q does not hold %q", out.String(), want)
		}
	}
}
