package authz_test

import (
	"reflect"
	"testing"

	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

func holds(principal, scope string) bool {
	for _, s := range authz.ServiceScopes(principal) {
		if s == scope {
			return true
		}
	}
	return false
}

func TestEvalRunHeldOnlyByServiceTeamAI(t *testing.T) { // scenario: eval.run is held only by service-team-ai
	principals := []string{"service-team-ai", "service-team-eval", "service-team-notification"}
	for _, p := range principals {
		if got, want := holds(p, "eval.run"), p == "service-team-ai"; got != want {
			t.Errorf("%s holds eval.run = %v, want %v", p, got, want)
		}
		if got, want := holds(p, "consent.read"), p == "service-team-eval"; got != want {
			t.Errorf("%s holds consent.read = %v, want %v", p, got, want)
		}
	}
}

func TestServicePrincipalTableKeepsExistingGrants(t *testing.T) { // scenario: eval.run is held only by service-team-ai
	if !holds("service-team-notification", "identity.read") {
		t.Error("service-team-notification must keep identity.read")
	}
}

func TestUnknownServicePrincipalHoldsNothing(t *testing.T) { // scenario: eval.run is held only by service-team-ai
	for _, p := range []string{"", "service-unknown", "service-eval-synth", "buyer-1"} {
		if got := authz.ServiceScopes(p); len(got) != 0 {
			t.Errorf("%q must hold no scopes, got %v", p, got)
		}
	}
}

func TestServicePrincipalRecognisedFromMetadataWithoutToken(t *testing.T) { // scenario: A service principal is recognised from metadata without a token
	md := metadata.Pairs("x-principal-id", "service-team-eval", "x-principal-type", "service")
	id, scopes, ok := authz.ResolveServicePrincipal(md)
	if !ok || id != "service-team-eval" {
		t.Fatalf("expected service-team-eval to resolve, got id=%q ok=%v", id, ok)
	}
	if !reflect.DeepEqual(scopes, authz.ServiceScopes("service-team-eval")) {
		t.Fatalf("scopes %v must equal the configured scopes %v", scopes, authz.ServiceScopes("service-team-eval"))
	}
	if len(md.Get("authorization")) != 0 {
		t.Fatal("no token may be involved")
	}
}

func TestServicePrincipalResolutionIgnoresClientClaimedScopes(t *testing.T) { // scenario: A service principal is recognised from metadata without a token
	md := metadata.Pairs("x-principal-id", "service-team-notification", "x-principal-type", "service", "x-principal-scopes", "admin,eval.run")
	_, scopes, ok := authz.ResolveServicePrincipal(md)
	if !ok {
		t.Fatal("expected resolution")
	}
	for _, s := range scopes {
		if s == "admin" || s == "eval.run" {
			t.Fatalf("claimed scope %s must not be honoured, got %v", s, scopes)
		}
	}
}

func TestNonServiceOrUnknownMetadataDoesNotResolve(t *testing.T) { // scenario: A service principal is recognised from metadata without a token
	cases := map[string]metadata.MD{
		"user type claiming a service id": metadata.Pairs("x-principal-id", "service-team-eval", "x-principal-type", "user"),
		"unknown service id":              metadata.Pairs("x-principal-id", "service-nope", "x-principal-type", "service"),
		"no principal metadata":           {},
	}
	for name, md := range cases {
		if _, _, ok := authz.ResolveServicePrincipal(md); ok {
			t.Errorf("%s must not resolve", name)
		}
	}
}
