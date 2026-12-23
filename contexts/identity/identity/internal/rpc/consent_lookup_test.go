package rpc_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type fakeConsentStore struct {
	mu      sync.Mutex
	granted map[string]bool
	calls   [][2]string
}

func (f *fakeConsentStore) LatestConsentGranted(_ context.Context, userID, purpose string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, [2]string{userID, purpose})
	return f.granted[userID+"|"+purpose], nil
}

func startConsentServer(t *testing.T, fake *fakeConsentStore) identityv1.ConsentLookupServiceClient {
	t.Helper()
	logger := discardLogger()
	users := storetest.NewInMemoryUserRepository()
	sess := storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	svc := newSvc(t, users, sess)
	conn := startWire(t, rpc.Handlers{
		Auth:    rpc.NewAuthHandler(svc),
		Consent: rpc.NewConsentLookupHandler(fake, logger),
	}, logger)
	return identityv1.NewConsentLookupServiceClient(conn)
}

func principalCtxMD(id, typ, scopes string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"x-principal-id", id, "x-principal-type", typ, "x-principal-scopes", scopes,
	)), cancel
}

func evalCtx() (context.Context, context.CancelFunc) {
	return principalCtxMD("service-team-eval", "service", "consent.read")
}

func TestGetUserConsentRPC_GrantedReported(t *testing.T) { // scenario: granted
	fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": true}}
	c := startConsentServer(t, fake)
	ctx, cancel := evalCtx()
	defer cancel()
	resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
	if err != nil {
		t.Fatalf("GetUserConsent: %v", err)
	}
	if !resp.GetGranted() {
		t.Fatal("granted = false, want true")
	}
}

func TestGetUserConsentRPC_WithdrawnOrNoRecordOrUnknownIsFalse(t *testing.T) { // scenario: withdrawn / no record / unknown or deleted
	fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": false}}
	c := startConsentServer(t, fake)
	for _, uid := range []string{"u1", "never-recorded", "unknown-user", ""} {
		ctx, cancel := evalCtx()
		resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: uid, Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
		cancel()
		if uid == "" {
			if status.Code(err) != codes.InvalidArgument && err != nil {
				t.Fatalf("empty user: code = %v", status.Code(err))
			}
			continue
		}
		if err != nil {
			t.Fatalf("user %q: %v", uid, err)
		}
		if resp.GetGranted() {
			t.Fatalf("user %q: granted = true, want false", uid)
		}
	}
}

func TestGetUserConsentRPC_PurposeMappedToStoredName(t *testing.T) { // scenario: granted
	fake := &fakeConsentStore{granted: map[string]bool{"u1|MARKETING": true}}
	c := startConsentServer(t, fake)
	ctx, cancel := evalCtx()
	defer cancel()
	resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_MARKETING})
	if err != nil {
		t.Fatalf("GetUserConsent: %v", err)
	}
	if !resp.GetGranted() {
		t.Fatal("MARKETING consent not resolved: purpose must reach the store as \"MARKETING\"")
	}
}

func TestGetUserConsentRPC_UnspecifiedPurposeInvalid(t *testing.T) { // scenario: Unspecified purpose is invalid
	fake := &fakeConsentStore{granted: map[string]bool{}}
	c := startConsentServer(t, fake)
	ctx, cancel := evalCtx()
	defer cancel()
	_, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_UNSPECIFIED})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
}

func TestGetUserConsentRPC_UserPrincipalsDenied(t *testing.T) { // scenario: A user principal is denied
	cases := map[string]string{
		"buyer":               "listing.read,order.write",
		"seller":              "listing.write,listing.read",
		"admin":               "admin,eval.admin,eval.label",
		"user claiming scope": "consent.read",
		"labeler":             "eval.label",
	}
	for name, scopes := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": true}}
			c := startConsentServer(t, fake)
			ctx, cancel := principalCtxMD("user-1", "user", scopes)
			defer cancel()
			resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
			}
			if resp.GetGranted() {
				t.Fatal("granted leaked to a denied caller")
			}
		})
	}
}

func TestGetUserConsentRPC_ServiceWithoutScopeDenied(t *testing.T) { // scenario: A service without the scope is denied
	for id, scopes := range map[string]string{
		"service-team-notification": "identity.read",
		"service-team-ai":           "features.read,eval.run",
	} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": true}}
			c := startConsentServer(t, fake)
			ctx, cancel := principalCtxMD(id, "service", scopes)
			defer cancel()
			_, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
			}
		})
	}
}

func TestGetUserConsentRPC_AnonymousUnauthenticated(t *testing.T) { // scenario: Anonymous caller is unauthenticated
	fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": true}}
	c := startConsentServer(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("code = %v (%v), want Unauthenticated", status.Code(err), err)
	}
	if resp.GetGranted() {
		t.Fatal("granted leaked to an anonymous caller")
	}
}

func TestGetUserConsentRPC_OtherServiceWithScopeDenied(t *testing.T) { // scenario: A service without the scope is denied
	for _, id := range []string{"service-team-notification", "service-team-ai", "service-order"} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeConsentStore{granted: map[string]bool{"u1|ANALYTICS": true}}
			c := startConsentServer(t, fake)
			ctx, cancel := principalCtxMD(id, "service", "consent.read")
			defer cancel()
			resp, err := c.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{UserId: "u1", Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS})
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
			}
			if resp.GetGranted() {
				t.Fatal("granted leaked to a service other than service-team-eval")
			}
			if len(fake.calls) != 0 {
				t.Fatal("store read for a denied caller")
			}
		})
	}
}
