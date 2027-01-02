package verification_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "verification", map[string]testkit.FieldLimit{
		"documents":     {Max: verification.MaxDocuments, Unit: "items"},
		"document_size": {Max: verification.MaxUploadBytes, Unit: "bytes"},
	})
}
