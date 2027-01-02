package rpc

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "search", map[string]testkit.FieldLimit{
		"saved_query": {Max: maxSavedQueryRunes, Unit: "characters"},
	})
}
