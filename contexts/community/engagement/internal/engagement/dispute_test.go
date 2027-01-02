package engagement_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func TestDisputeService(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewFakeDisputeRepository()
	svc := engagement.NewDisputeService(repo, heldBy("seller-101"), auditx.NewGate(&disputeAuditFake{log: &disputeCallLog{}}, nil), nil).
		WithPictures(uploaded(t, "buyer-101", store.UploadPurposeEvidence, "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"))

	t.Run("CreateDispute Validations", func(t *testing.T) {
		for _, c := range []struct {
			in   engagement.DisputeInput
			want error
		}{
			{engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, ReturnID: "r-1", BuyerID: "buyer-1", Reason: "x"}, engagement.ErrEmptyOrderID},
			{engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "order-1", BuyerID: "buyer-1", Reason: "x"}, engagement.ErrEmptyReturnID},
			{engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "order-1", ReturnID: "r-1", Reason: "x"}, engagement.ErrEmptyClaimantID},
			{engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "order-1", ReturnID: "r-1", BuyerID: "buyer-1", Reason: "   "}, engagement.ErrDisputeNoteRequired},
		} {
			if _, err := svc.CreateDispute(ctx, c.in); !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
		}
	})

	t.Run("Lifecycle: Create -> Get -> Resolve", func(t *testing.T) {
		disp, err := svc.CreateDispute(ctx, engagement.DisputeInput{
			ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER,
			OrderID:    "order-101", ReturnID: "r-101", BuyerID: "buyer-101", Reason: "Sản phẩm bị trầy xước nặng",
			EvidenceURLs: []string{"0f8fad5b-d9cb-469f-a165-70867728950e.jpg"},
		})
		if err != nil {
			t.Fatalf("unexpected error creating dispute: %v", err)
		}
		if disp.ID == "" {
			t.Fatal("expected dispute ID")
		}
		if disp.Status != store.DisputeStatusOpen {
			t.Fatalf("expected OPEN status, got %s", disp.Status)
		}

		// Get dispute validation
		_, err = svc.GetDispute(ctx, "")
		if !errors.Is(err, engagement.ErrEmptyDisputeID) {
			t.Fatalf("expected ErrEmptyDisputeID, got %v", err)
		}

		// Get dispute
		fetched, err := svc.GetDispute(ctx, disp.ID)
		if err != nil {
			t.Fatalf("unexpected error getting dispute: %v", err)
		}
		if fetched.Reason != "Sản phẩm bị trầy xước nặng" {
			t.Fatalf("unexpected reason: %s", fetched.Reason)
		}

		// Resolve dispute validation
		_, err = svc.ResolveDispute(ctx, "adm-1", "", store.DisputeStatusResolved, 0, 0, "Xong")
		if !errors.Is(err, engagement.ErrEmptyDisputeID) {
			t.Fatalf("expected ErrEmptyDisputeID, got %v", err)
		}

		_, err = svc.ResolveDispute(ctx, "adm-1", disp.ID, store.DisputeStatus("INVALID_STATUS"), 0, 0, "Xong")
		if !errors.Is(err, engagement.ErrInvalidDisputeStatus) {
			t.Fatalf("expected ErrInvalidDisputeStatus, got %v", err)
		}

		// Resolve dispute successfully
		resolved, err := svc.ResolveDispute(ctx, "adm-1", disp.ID, store.DisputeStatusInvestigating, 0, 0, "Hoàn tiền 50% cho người mua")
		if err != nil {
			t.Fatalf("investigating: %v", err)
		}
		resolved, err = svc.ResolveDispute(ctx, "adm-1", disp.ID, store.DisputeStatusResolved, sellerFavour, 0, "Hoàn tiền 50% cho người mua")
		if err != nil {
			t.Fatalf("unexpected error resolving dispute: %v", err)
		}
		if resolved.Status != store.DisputeStatusResolved {
			t.Fatalf("expected RESOLVED status, got %s", resolved.Status)
		}
		if resolved.Resolution != "Hoàn tiền 50% cho người mua" {
			t.Fatalf("unexpected resolution: %s", resolved.Resolution)
		}

		// Try resolving already closed dispute -> ErrDisputeClosed
		_, err = svc.ResolveDispute(ctx, "adm-1", disp.ID, store.DisputeStatusRejected, 0, 0, "Từ chối sau khi đã đóng")
		if !errors.Is(err, engagement.ErrInvalidTransition) && !errors.Is(err, engagement.ErrDisputeClosed) {
			t.Fatalf("expected ErrDisputeClosed, got %v", err)
		}
	})
}

// ── Dispute escalation (engagement-dispute-escalation task 3) ──

type disputeCallLog struct{ calls []string }

// disputeAuditFake is the true external boundary (the audit service).
type disputeAuditFake struct {
	log    *disputeCallLog
	events []auditx.Event
	err    error
}

func (a *disputeAuditFake) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.log.calls = append(a.log.calls, "audit")
	if a.err != nil {
		return a.err
	}
	a.events = append(a.events, ev)
	return nil
}

// disputeSpyRepo records the order of the calls.
type disputeSpyRepo struct {
	*storetest.FakeDisputeRepository
	log          *disputeCallLog
	updateErr    error
	beforeUpdate func()
}

func (r *disputeSpyRepo) UpdateDispute(ctx context.Context, d store.Dispute, prev store.DisputeStatus, resolverID string) (store.Dispute, error) {
	r.log.calls = append(r.log.calls, "update")
	if hook := r.beforeUpdate; hook != nil {
		r.beforeUpdate = nil
		hook()
	}
	if r.updateErr != nil {
		return store.Dispute{}, r.updateErr
	}
	return r.FakeDisputeRepository.UpdateDispute(ctx, d, prev, resolverID)
}

func (r *disputeSpyRepo) changes() []*engagementv1.DisputeChanged {
	var out []*engagementv1.DisputeChanged
	for _, e := range r.Events() {
		if e.GetPreviousStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_UNSPECIFIED {
			out = append(out, e)
		}
	}
	return out
}

type disputeFixture struct {
	svc   *engagement.DisputeService
	repo  *disputeSpyRepo
	audit *disputeAuditFake
	log   *disputeCallLog
}

func newDisputeFixture() *disputeFixture {
	log := &disputeCallLog{}
	repo := &disputeSpyRepo{FakeDisputeRepository: storetest.NewFakeDisputeRepository(), log: log}
	audit := &disputeAuditFake{log: log}
	return &disputeFixture{svc: engagement.NewDisputeService(repo, heldBy("seller-1"), auditx.NewGate(audit, nil), nil), repo: repo, audit: audit, log: log}
}

func (f *disputeFixture) seed(ctx context.Context, t *testing.T, status store.DisputeStatus, returnID string) string {
	t.Helper()
	d, err := f.repo.CreateDispute(ctx, store.Dispute{
		OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "r",
		Status: status, ReturnID: returnID, AwardLimit: 429000,
	})
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}

func (f *disputeFixture) get(ctx context.Context, t *testing.T, id string) store.Dispute {
	t.Helper()
	d, err := f.repo.GetDispute(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f *disputeFixture) assertUntouched(t *testing.T, id string, status store.DisputeStatus) {
	t.Helper()
	got := f.get(t.Context(), t, id)
	if got.Status != status || got.Resolution != "" || got.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED {
		t.Fatalf("dispute must be unchanged: %+v", got)
	}
	if len(f.audit.events) != 0 || len(f.repo.changes()) != 0 {
		t.Fatalf("no audit event / fact expected, got %d / %d", len(f.audit.events), len(f.repo.changes()))
	}
}

const (
	buyerFavour  = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
	sellerFavour = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR
)

// Scenario: Dispute escalation: Open dispute moves to investigating
func TestResolveDisputeOpenToInvestigating(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusOpen, "r-1")
	got, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusInvestigating, 0, 0, "looking into it")
	if err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if got.Status != store.DisputeStatusInvestigating || got.Resolution != "looking into it" {
		t.Fatalf("got %+v", got)
	}
	if st := f.get(t.Context(), t, id); st.Status != store.DisputeStatusInvestigating || st.Resolution != "looking into it" {
		t.Fatalf("persisted %+v", st)
	}
	if c := f.repo.changes(); len(c) != 1 || c[0].GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING {
		t.Fatalf("want one INVESTIGATING change, got %v", c)
	}
}

// Scenario: Dispute escalation: Investigating note can be updated
func TestResolveDisputeInvestigatingNoteUpdate(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	got, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusInvestigating, 0, 0, "  new note ")
	if err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if got.Status != store.DisputeStatusInvestigating || got.Resolution != "new note" {
		t.Fatalf("got %+v", got)
	}
	if st := f.get(t.Context(), t, id); st.Status != store.DisputeStatusInvestigating || st.Resolution != "new note" {
		t.Fatalf("persisted %+v", st)
	}
}

// Scenario: Dispute escalation: Audit is written before the update
func TestResolveDisputeAuditBeforeUpdateAndEvent(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, buyerFavour, 429000, " refund buyer "); err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if got := f.log.calls; len(got) != 2 || got[0] != "audit" || got[1] != "update" {
		t.Fatalf("call order = %v, want [audit resolve]", got)
	}
	if len(f.audit.events) != 1 {
		t.Fatalf("want 1 event, got %d", len(f.audit.events))
	}
	ev := f.audit.events[0]
	if ev.ActorID != "adm-1" || ev.Action != "dispute.resolve" || ev.TargetType != "dispute" || ev.TargetID != id {
		t.Errorf("unexpected event %+v", ev)
	}
	want := map[string]string{"resolution": "refund buyer", "order_id": "o-1", "status": "resolved", "ruling": "buyer_favour", "return_id": "r-1", "awarded_value": "429000", "about_user_ids": "buyer-1,seller-1"}
	if len(ev.Metadata) != len(want) {
		t.Errorf("metadata = %v, want %v", ev.Metadata, want)
	}
	for k, v := range want {
		if ev.Metadata[k] != v {
			t.Errorf("metadata[%s] = %q, want %q", k, ev.Metadata[k], v)
		}
	}
	if len(f.repo.changes()) != 1 {
		t.Fatalf("want 1 fact, got %d", len(f.repo.changes()))
	}
	fact := f.repo.changes()[0]
	if fact.GetDisputeId() != id || fact.GetOrderId() != "o-1" || fact.GetReturnId() != "r-1" ||
		fact.GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED ||
		fact.GetRuling() != buyerFavour || fact.GetResolverId() != "adm-1" {
		t.Errorf("fact = %v", fact)
	}
	if fact.GetChangedAt() == nil || time.Since(fact.GetChangedAt().AsTime()) > time.Minute {
		t.Errorf("changed_at = %v", fact.GetChangedAt())
	}
}

// Scenario: Dispute escalation: Seller-favour ruling is announced
func TestResolveDisputeSellerFavourFact(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	got, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, sellerFavour, 0, "no fault")
	if err != nil || got.Ruling != sellerFavour {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(f.repo.changes()) != 1 || f.repo.changes()[0].GetRuling() != sellerFavour {
		t.Fatalf("facts = %v", f.repo.changes())
	}
	if f.audit.events[0].Metadata["ruling"] != "seller_favour" {
		t.Errorf("metadata = %v", f.audit.events[0].Metadata)
	}
}

// Scenario: Dispute escalation: Rejected dispute carries no ruling
func TestResolveDisputeRejectedFactNoRuling(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusRejected, 0, 0, "no merit"); err != nil {
		t.Fatal(err)
	}
	if len(f.repo.changes()) != 1 || f.repo.changes()[0].GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED ||
		f.repo.changes()[0].GetRuling() != engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED {
		t.Fatalf("facts = %v", f.repo.changes())
	}
	if f.audit.events[0].Metadata["ruling"] != "" {
		t.Errorf("ruling metadata = %q", f.audit.events[0].Metadata["ruling"])
	}
}

// Scenario: Dispute escalation: Open dispute can be rejected as spam
func TestResolveDisputeOpenToRejectedService(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusOpen, "r-1")
	got, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusRejected, 0, 0, "spam")
	if err != nil || got.Status != store.DisputeStatusRejected {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(f.audit.events) != 1 || len(f.repo.changes()) != 1 {
		t.Fatalf("events=%d facts=%d", len(f.audit.events), len(f.repo.changes()))
	}
}

// Scenario: Dispute escalation: Audit down blocks the ruling
func TestResolveDisputeAuditDownNoEvent(t *testing.T) {
	for name, mk := range map[string]func(f *disputeFixture) *engagement.DisputeService{
		"audit error": func(f *disputeFixture) *engagement.DisputeService {
			f.audit.err = errors.New("audit down")
			return f.svc
		},
		"timeout": func(f *disputeFixture) *engagement.DisputeService {
			f.audit.err = context.DeadlineExceeded
			return f.svc
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDisputeFixture()
			id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
			svc := mk(f)
			_, err := svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, buyerFavour, 429000, "x")
			requireAuditUnavailable(t, err)
			f.assertUntouched(t, id, store.DisputeStatusInvestigating)
			for _, c := range f.log.calls {
				if c == "update" {
					t.Fatalf("repository written despite audit failure: %v", f.log.calls)
				}
			}
		})
	}
}

// Scenario: Dispute escalation: A failed update leaves no event
func TestResolveDisputeUpdateFailureNoFactThenRetry(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	f.repo.updateErr = errors.New("db down")
	_, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, buyerFavour, 429000, "x")
	if err == nil || status.Code(err) == codes.Unavailable || errors.Is(err, engagement.ErrInvalidTransition) {
		t.Fatalf("want a plain internal error, got %v", err)
	}
	if len(f.repo.changes()) != 0 || f.get(t.Context(), t, id).Status != store.DisputeStatusInvestigating {
		t.Fatalf("failed update must leave dispute and facts untouched")
	}
	f.repo.updateErr = nil
	got, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, buyerFavour, 429000, "x")
	if err != nil || got.Status != store.DisputeStatusResolved {
		t.Fatalf("retry = %+v, %v", got, err)
	}
	if len(f.repo.changes()) != 1 {
		t.Fatalf("want exactly 1 fact after retry, got %d", len(f.repo.changes()))
	}
	if len(f.audit.events) != 2 {
		t.Fatalf("audit events = %d, want one per attempt", len(f.audit.events))
	}
}

// Scenario: Dispute escalation: Open dispute cannot be resolved directly
func TestResolveDisputeOpenToResolvedRefusedService(t *testing.T) {
	for _, ruling := range []engagementv1.DisputeRuling{0, buyerFavour} {
		f := newDisputeFixture()
		id := f.seed(t.Context(), t, store.DisputeStatusOpen, "r-1")
		_, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, ruling, 0, "x")
		if !errors.Is(err, engagement.ErrInvalidTransition) {
			t.Fatalf("ruling %v: want ErrInvalidTransition, got %v", ruling, err)
		}
		f.assertUntouched(t, id, store.DisputeStatusOpen)
	}
}

// Scenario: Dispute escalation: Closed dispute stays closed
func TestResolveDisputeClosedStaysClosedService(t *testing.T) {
	for _, closed := range []store.DisputeStatus{store.DisputeStatusResolved, store.DisputeStatusRejected} {
		for _, to := range []store.DisputeStatus{store.DisputeStatusInvestigating, store.DisputeStatusResolved, store.DisputeStatusRejected} {
			f := newDisputeFixture()
			id := f.seed(t.Context(), t, closed, "")
			_, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, to, 0, 0, "x")
			if !errors.Is(err, engagement.ErrInvalidTransition) && !errors.Is(err, engagement.ErrDisputeClosed) {
				t.Fatalf("%s->%s: want invalid transition, got %v", closed, to, err)
			}
			f.assertUntouched(t, id, closed)
		}
	}
}

// Scenario: Dispute escalation: Return-linked resolution needs a ruling
func TestResolveReturnLinkedWithoutRulingService(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "r-1")
	_, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusResolved, 0, 0, "x")
	if !errors.Is(err, engagement.ErrRulingRequired) {
		t.Fatalf("want ErrRulingRequired, got %v", err)
	}
	f.assertUntouched(t, id, store.DisputeStatusInvestigating)
}

// Scenario: Dispute escalation: Ruling on a non-resolving status is invalid
func TestResolveRulingWithNonResolvedStatusService(t *testing.T) {
	cases := []struct {
		from, to store.DisputeStatus
	}{
		{store.DisputeStatusOpen, store.DisputeStatusInvestigating},
		{store.DisputeStatusInvestigating, store.DisputeStatusRejected},
	}
	for _, c := range cases {
		f := newDisputeFixture()
		id := f.seed(t.Context(), t, c.from, "r-1")
		_, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, c.to, buyerFavour, 429000, "x")
		if !errors.Is(err, engagement.ErrRulingNotAllowed) {
			t.Fatalf("%s->%s: want ErrRulingNotAllowed, got %v", c.from, c.to, err)
		}
		f.assertUntouched(t, id, c.from)
	}
}

// Scenario: Dispute escalation: Open dispute moves to investigating (unknown id and invalid inputs)
func TestResolveDisputeInputValidationService(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "")
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", "", store.DisputeStatusResolved, 0, 0, "x"); !errors.Is(err, engagement.ErrEmptyDisputeID) {
		t.Fatalf("empty id: %v", err)
	}
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusOpen, 0, 0, "x"); !errors.Is(err, engagement.ErrInvalidDisputeStatus) {
		t.Fatalf("OPEN target: %v", err)
	}
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", "missing", store.DisputeStatusResolved, 0, 0, "x"); !errors.Is(err, store.ErrDisputeNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	f.assertUntouched(t, id, store.DisputeStatusInvestigating)
}

// Scenario: Dispute escalation: Resolution note is trimmed and empty note audited as empty
func TestResolveDisputeNoteTrimmedAndEmptyAuditedService(t *testing.T) {
	f := newDisputeFixture()
	id := f.seed(t.Context(), t, store.DisputeStatusInvestigating, "")
	if _, err := f.svc.ResolveDispute(context.Background(), "adm-1", id, store.DisputeStatusInvestigating, 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if v, ok := f.audit.events[0].Metadata["resolution"]; !ok || v != "" {
		t.Fatalf("resolution = %q present=%v", v, ok)
	}
	if v, ok := f.audit.events[0].Metadata["return_id"]; !ok || v != "" {
		t.Fatalf("return_id = %q present=%v", v, ok)
	}
}

// Scenario: Dispute escalation: GetDispute shows the link and the ruling (service half: create carries return_id)
func TestCreateDisputeCarriesReturnID(t *testing.T) {
	f := newDisputeFixture()
	d, err := f.svc.CreateDispute(context.Background(), engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: " r-9 ", BuyerID: "buyer-1", Reason: "broken"})
	if err != nil {
		t.Fatal(err)
	}
	if d.ReturnID != "r-9" || d.Status != store.DisputeStatusOpen {
		t.Fatalf("got %+v", d)
	}
	if st := f.get(t.Context(), t, d.ID); st.ReturnID != "r-9" {
		t.Fatalf("persisted %+v", st)
	}
}

// Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
func TestCreateDisputeSecondOpenForReturnRefusedService(t *testing.T) {
	f := newDisputeFixture()
	if _, err := f.svc.CreateDispute(context.Background(), engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: "r-1", BuyerID: "buyer-1", Reason: "a"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.CreateDispute(context.Background(), engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: "r-1", BuyerID: "buyer-1", Reason: "b"})
	if !errors.Is(err, store.ErrOpenDisputeExists) {
		t.Fatalf("want ErrOpenDisputeExists, got %v", err)
	}
}

// Scenario: Dispute escalation: Buyer and seller list the order's disputes newest first
func TestListOrderDisputesNewestFirst(t *testing.T) {
	f := newDisputeFixture()
	ctx := context.Background()
	var ids []string
	for i := 0; i < 3; i++ {
		d, err := f.svc.CreateDispute(ctx, engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: fmt.Sprintf("r-%d", i), BuyerID: "buyer-1", Reason: "r"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
		time.Sleep(2 * time.Millisecond)
	}
	if _, err := f.svc.CreateDispute(ctx, engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-2", ReturnID: "r-other", BuyerID: "buyer-1", Reason: "other"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.ListOrderDisputes(ctx, "o-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != ids[2] || got[2].ID != ids[0] {
		t.Fatalf("got %+v, want newest first %v", got, ids)
	}
	empty, err := f.svc.ListOrderDisputes(ctx, "o-none")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty = %v, %v", empty, err)
	}
	if _, err := f.svc.ListOrderDisputes(ctx, "  "); !errors.Is(err, engagement.ErrEmptyOrderID) {
		t.Fatalf("blank order id: %v", err)
	}
}

// Scenario: Dispute escalation: Admin lists open disputes oldest first
func TestListDisputesOldestFirstAndWritesNoAudit(t *testing.T) {
	f := newDisputeFixture()
	ctx := context.Background()
	var ids []string
	for i := 0; i < 3; i++ {
		d, err := f.svc.CreateDispute(ctx, engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: fmt.Sprintf("r-%d", i), BuyerID: "buyer-1", Reason: "r"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
		time.Sleep(2 * time.Millisecond)
	}
	got, _, err := f.svc.ListDisputes(ctx, "", store.DisputeStatusOpen, 10, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != ids[0] || got[2].ID != ids[2] {
		t.Fatalf("got %+v, want oldest first %v", got, ids)
	}
	if len(f.audit.events) != 0 {
		t.Fatalf("listing must not audit, got %d", len(f.audit.events))
	}
}

// Scenario: Dispute escalation: Pagination boundary
func TestListDisputesPaginationService(t *testing.T) {
	f := newDisputeFixture()
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := f.svc.CreateDispute(ctx, engagement.DisputeInput{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderID: "o-1", ReturnID: fmt.Sprintf("r-%d", i), BuyerID: "buyer-1", Reason: "r"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	p1, next, err := f.svc.ListDisputes(ctx, "", store.DisputeStatusOpen, 2, "")
	if err != nil || len(p1) != 2 || next == "" {
		t.Fatalf("page1 = %d next=%q err=%v", len(p1), next, err)
	}
	p2, next2, err := f.svc.ListDisputes(ctx, "", store.DisputeStatusOpen, 2, next)
	if err != nil || len(p2) != 1 || next2 != "" {
		t.Fatalf("page2 = %d next=%q err=%v", len(p2), next2, err)
	}
	if p2[0].ID == p1[0].ID || p2[0].ID == p1[1].ID {
		t.Fatal("pages overlap")
	}
}

// Scenario: Dispute escalation: A stale investigating update does not reopen a resolved dispute
func TestResolveDisputeStaleInvestigatingUpdateRefused(t *testing.T) {
	f := newDisputeFixture()
	ctx := context.Background()
	id := f.seed(ctx, t, store.DisputeStatusInvestigating, "r-1")
	f.repo.beforeUpdate = func() {
		cur := f.get(ctx, t, id)
		cur.Status = store.DisputeStatusResolved
		cur.Ruling = buyerFavour
		cur.Resolution = "admin A ruling"
		if _, err := f.repo.UpdateDispute(ctx, cur, store.DisputeStatusInvestigating, "adm-a"); err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.svc.ResolveDispute(ctx, "adm-b", id, store.DisputeStatusInvestigating, 0, 0, "late note")
	if !errors.Is(err, store.ErrDisputeNotInState) {
		t.Fatalf("err = %v, want ErrDisputeNotInState", err)
	}
	got := f.get(ctx, t, id)
	if got.Status != store.DisputeStatusResolved || got.Ruling != buyerFavour || got.Resolution != "admin A ruling" {
		t.Fatalf("stored = %+v, want admin A's resolution untouched", got)
	}
	if len(f.repo.changes()) != 1 {
		t.Fatalf("DisputeChanged facts = %d, want 1", len(f.repo.changes()))
	}
}

type heldBy string

func (h heldBy) OpenDisputeHold(context.Context, string, string, string, string) (string, int64, bool, error) {
	return string(h), 429000, false, nil
}

type unstoredRepo struct {
	*storetest.FakeDisputeRepository
}

func (unstoredRepo) CreateDispute(context.Context, store.Dispute) (store.Dispute, error) {
	return store.Dispute{}, errors.New("db down")
}

// Scenario: Dispute hold: A failed write is logged without the person
func TestAHoldWithoutADisputeIsLoggedWithoutThePerson(t *testing.T) {
	var out bytes.Buffer
	svc := engagement.NewDisputeService(unstoredRepo{storetest.NewFakeDisputeRepository()}, heldBy("seller-9"),
		auditx.NewGate(&disputeAuditFake{log: &disputeCallLog{}}, nil), slog.New(slog.NewTextHandler(&out, nil))).
		WithPictures(uploaded(t, "buyer-9", store.UploadPurposeEvidence, "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"))
	_, err := svc.CreateDispute(context.Background(), engagement.DisputeInput{
		ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER,
		OrderID:    "o-1", ReturnID: "r-1", BuyerID: "buyer-9", Reason: "typed-reason",
		EvidenceURLs: []string{"0f8fad5b-d9cb-469f-a165-70867728950e.jpg"},
	})
	if err == nil {
		t.Fatal("CreateDispute succeeded although the write failed")
	}
	line := out.String()
	for _, want := range []string{"level=ERROR", "return_id=r-1", "dispute_id="} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q does not hold %q", line, want)
		}
	}
	for _, banned := range []string{"buyer-9", "seller-9", "typed-reason", "typed-link"} {
		if strings.Contains(line, banned) {
			t.Errorf("log holds %q: %q", banned, line)
		}
	}
}
