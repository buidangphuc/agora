package rpc

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "eval", map[string]testkit.FieldLimit{
		"review_note":   {Max: maxReason, Unit: "characters"},
		"critique":      {Max: maxCritique, Unit: "characters"},
		"edited_answer": {Max: maxEditedAnswer, Unit: "characters"},
	})
}
