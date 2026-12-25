package verification_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
)

func TestEveryDecisionAliasMapsToItsOwnSide(t *testing.T) {
	for want, aliases := range map[string][]string{
		"approve": {"approve", "approved", "verify", "verified", " APPROVED\n"},
		"reject":  {"reject", "rejected", "deny", "denied", "Denied"},
	} {
		for _, alias := range aliases {
			if got, err := verification.NormalizeDecision(alias); err != nil || got != want {
				t.Errorf("NormalizeDecision(%q) = %q, %v; want %q", alias, got, err, want)
			}
		}
	}
	for _, unknown := range []string{"", "approve reject", "unverified", "not approved"} {
		if got, err := verification.NormalizeDecision(unknown); !errors.Is(err, verification.ErrInvalidReview) || got != "" {
			t.Errorf("NormalizeDecision(%q) = %q, %v; want ErrInvalidReview", unknown, got, err)
		}
	}
}
