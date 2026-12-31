package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func member(id string, permissions ...string) context.Context {
	return ctxAs(id, "user", strings.Join(append([]string{"listing.read"}, permissions...), ","))
}

func TestEachKycCallNeedsItsPermission(t *testing.T) {
	calls := []struct {
		name, permission string
		call             func(e *kycEnv, ctx context.Context, id string) error
	}{
		{"ListKycSubmissions", staffperm.KycView, func(e *kycEnv, ctx context.Context, _ string) error {
			_, err := e.h.ListKycSubmissions(ctx, &verificationv1.ListKycSubmissionsRequest{})
			return err
		}},
		{"GetVerificationStatus", staffperm.KycView, func(e *kycEnv, ctx context.Context, _ string) error {
			_, err := e.h.GetVerificationStatus(ctx, &verificationv1.GetVerificationStatusRequest{UserId: "seller_1"})
			return err
		}},
		{"GetKycDocumentUrl", staffperm.KycOpenDocument, func(e *kycEnv, ctx context.Context, id string) error {
			_, err := e.h.GetKycDocumentUrl(ctx, &verificationv1.GetKycDocumentUrlRequest{SubmissionId: id})
			return err
		}},
		{"ReviewKyc", staffperm.KycDecide, func(e *kycEnv, ctx context.Context, id string) error {
			_, err := e.h.ReviewKyc(ctx, &verificationv1.ReviewKycRequest{Id: id, ReviewDecision: verificationv1.KycDecision_KYC_DECISION_APPROVE})
			return err
		}},
	}
	refused := map[string]context.Context{
		"visitor":          anonymous(),
		"seller":           ctxAs("u-9", "user", "listing.read,listing.write"),
		"admin scope only": ctxAs("adm", "user", "listing.read,admin"),
		"service":          ctxAs("svc", "service", strings.Join([]string{staffperm.KycView, staffperm.KycOpenDocument, staffperm.KycDecide}, ",")),
	}
	members := []string{staffperm.KycView, staffperm.KycOpenDocument, staffperm.KycDecide}
	for _, c := range calls {
		e := newKyc(t)
		id, _ := e.submit(buyer("seller_1"), 1)
		for who, ctx := range refused {
			want := codes.PermissionDenied
			if who == "visitor" {
				want = codes.Unauthenticated
			}
			if err := c.call(e, ctx, id); status.Code(err) != want {
				t.Errorf("%s by %s = %v, want %v", c.name, who, err, want)
			}
		}
		for _, held := range members {
			if held == c.permission {
				continue
			}
			if err := c.call(e, member("m-1", held), id); status.Code(err) != codes.PermissionDenied {
				t.Errorf("%s by a member with %s = %v, want permission denied", c.name, held, err)
			}
		}
		if n := e.audit.count(); n != 0 {
			t.Errorf("%s: %d audit entries after refusals", c.name, n)
		}
		if err := c.call(e, member("m-1", c.permission), id); err != nil {
			t.Errorf("%s by a member with %s: %v", c.name, c.permission, err)
		}
	}
}

func TestStaffKycCallsAreAuditedFirst(t *testing.T) {
	e := newKyc(t)
	ctx := member("m-1", staffperm.KycView, staffperm.KycOpenDocument, staffperm.KycDecide)
	id, _ := e.submit(buyer("seller_1"), 1)
	other, _ := e.submit(buyer("seller_2"), 1)
	if _, err := e.h.GetKycDocumentUrl(ctx, &verificationv1.GetKycDocumentUrlRequest{SubmissionId: id}); err != nil {
		t.Fatalf("GetKycDocumentUrl: %v", err)
	}
	if err := e.review(ctx, id, "approve", 0); err != nil {
		t.Fatalf("ReviewKyc: %v", err)
	}
	if len(e.audit.events) != 2 || e.audit.events[0].ActorID != "m-1" || e.audit.events[1].ActorID != "m-1" {
		t.Fatalf("events = %+v, want two by m-1", e.audit.events)
	}
	e.audit.err = errors.New("audit down")
	resp, err := e.h.GetKycDocumentUrl(ctx, &verificationv1.GetKycDocumentUrlRequest{SubmissionId: other})
	if status.Code(err) != codes.Unavailable || resp.GetUrl() != "" {
		t.Errorf("GetKycDocumentUrl with audit down = %v, %v", resp, err)
	}
	wantCode(t, e.review(ctx, other, "approve", 0), codes.Unavailable)
	if got := e.status(buyer("seller_2"), "").GetStatus(); got != stPending {
		t.Errorf("status = %v, want pending", got)
	}
}
