package referral

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "referral", map[string]testkit.FieldLimit{
		"review_note": {Max: maxNoteRunes, Unit: "characters"},
	})
}
