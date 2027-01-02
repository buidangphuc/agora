package parcel_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "logistics", map[string]testkit.FieldLimit{
		"parcel_note": {Max: parcel.MaxNote, Unit: "characters"},
	})
}
