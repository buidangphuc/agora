package app

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

// Seller onboarding: the first grant is stored once
func TestBecomeSellerIsStoredAndAuditedOnce(t *testing.T) {
	url := migratedURL(t)
	s := logSettings(t, url)
	s.SellerTerms.Versions = []string{"V1", "V0"}
	audit := &fakeAudit{}
	s.Upstream.AuditAddr = startAudit(t, audit)
	r := start(t, s)
	waitServing(t, r)
	userID, reg := registerBuyer(t, r, "sally")
	auth := identityv1.NewAuthServiceClient(r.conn)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	userCtx := asSessionUser(ctx, t, userID, reg.GetToken())
	before := queryInt(t, url, `SELECT count(*) FROM identity_outbox_events WHERE aggregate_id = $1`, userID)

	for range 2 {
		if _, err := auth.BecomeSeller(userCtx, &identityv1.BecomeSellerRequest{TermsVersion: "V1"}); err != nil {
			t.Fatalf("BecomeSeller: %v", err)
		}
	}

	if n := queryInt(t, url, `SELECT count(*) FROM users, unnest(roles) role WHERE id = $1 AND role = 'seller'`, userID); n != 1 {
		t.Errorf("seller roles = %d, want 1", n)
	}
	if n := queryInt(t, url, `SELECT count(*) FROM identity_outbox_events WHERE aggregate_id = $1`, userID); n != before {
		t.Errorf("outbox rows of the user = %d, want %d as before", n, before)
	}
	audit.mu.Lock()
	defer audit.mu.Unlock()
	if len(audit.reqs) != 1 || audit.reqs[0].GetAction() != auditx.ActionAuthBecomeSeller {
		t.Errorf("audit entries = %v, want one %s", audit.reqs, auditx.ActionAuthBecomeSeller)
	}
}

// Seller onboarding: an unknown terms version is refused (wired SELLER_TERMS_VERSIONS)
func TestBecomeSellerWiredTermsRefuseOlderVersion(t *testing.T) {
	url := migratedURL(t)
	s := logSettings(t, url)
	s.SellerTerms.Versions = []string{"V1", "V0"}
	s.Upstream.AuditAddr = startAudit(t, &fakeAudit{})
	r := start(t, s)
	waitServing(t, r)
	userID, reg := registerBuyer(t, r, "tom")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := identityv1.NewAuthServiceClient(r.conn).BecomeSeller(asSessionUser(ctx, t, userID, reg.GetToken()),
		&identityv1.BecomeSellerRequest{TermsVersion: "V0"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("older version = %v, want InvalidArgument", err)
	}
	if n := queryInt(t, url, `SELECT count(*) FROM users WHERE id = $1 AND 'seller' = ANY(roles)`, userID); n != 0 {
		t.Fatal("the refused call added the seller role")
	}
}
