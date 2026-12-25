package identity_test

import (
	"context"
	"net"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/identity"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type consentServer struct {
	identityv1.UnimplementedConsentLookupServiceServer
	granted bool
	err     error
	caller  metadata.MD
	userID  string
	purpose identityv1.ConsentPurpose
}

func (s *consentServer) GetUserConsent(ctx context.Context, r *identityv1.GetUserConsentRequest) (*identityv1.GetUserConsentResponse, error) {
	s.caller, _ = metadata.FromIncomingContext(ctx)
	s.userID, s.purpose = r.GetUserId(), r.GetPurpose()
	if s.err != nil {
		return nil, s.err
	}
	return &identityv1.GetUserConsentResponse{Granted: s.granted}, nil
}

func consentClient(t *testing.T, s *consentServer) *identity.ConsentClient {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	identityv1.RegisterConsentLookupServiceServer(srv, s)
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(srv.Stop)
	c, err := identity.NewConsentClient(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestAnIdentityErrorIsNeverReadAsConsent(t *testing.T) {
	for name, tc := range map[string]struct {
		server *consentServer
		want   bool
		code   codes.Code
	}{
		"granted":            {&consentServer{granted: true}, true, codes.OK},
		"denied":             {&consentServer{}, false, codes.OK},
		"identity is down":   {&consentServer{err: status.Error(codes.Unavailable, "down")}, false, codes.Unavailable},
		"unknown user":       {&consentServer{err: status.Error(codes.NotFound, "user not found")}, false, codes.NotFound},
		"the call is denied": {&consentServer{err: status.Error(codes.PermissionDenied, "scope")}, false, codes.PermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := consentClient(t, tc.server).GetUserConsent(t.Context(), "buyer-1")
			if got != tc.want || status.Code(err) != tc.code {
				t.Errorf("consent = %v, err = %v, want %v with code %v", got, err, tc.want, tc.code)
			}
		})
	}
}

func TestTheLookupAsksForAnalyticsAsTheEvalServiceWhoeverCalls(t *testing.T) {
	buyer := auth.WithPrincipal(t.Context(), auth.Principal{ID: "buyer-2", Type: auth.TypeUser, Scopes: []string{"eval.feedback"}})
	for name, ctx := range map[string]context.Context{"a worker": t.Context(), "a buyer request": buyer} {
		t.Run(name, func(t *testing.T) {
			s := &consentServer{granted: true}
			if _, err := consentClient(t, s).GetUserConsent(ctx, "buyer-1"); err != nil {
				t.Fatal(err)
			}
			if s.userID != "buyer-1" || s.purpose != identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS {
				t.Errorf("asked for user %q and purpose %v", s.userID, s.purpose)
			}
			for key, want := range map[string]string{
				auth.MDPrincipalID: "service-eval", auth.MDPrincipalType: "service", auth.MDPrincipalScopes: "consent.read",
			} {
				if got := s.caller.Get(key); !slices.Equal(got, []string{want}) {
					t.Errorf("%s = %v, want only %s", key, got, want)
				}
			}
		})
	}
}
