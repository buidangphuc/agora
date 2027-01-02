package rpc

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/staff"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "identity", map[string]testkit.FieldLimit{
		"display_name":            {Max: identity.MaxDisplayName, Unit: "characters"},
		"recipient_name":          {Max: identity.MaxRecipientName, Unit: "characters"},
		"street":                  {Max: identity.MaxStreet, Unit: "characters"},
		"password":                {Min: identity.MinPasswordBytes, Max: identity.MaxPasswordBytes, Unit: "bytes"},
		"account_note":            {Max: maxNoteChars, Unit: "characters"},
		"staff_display_name":      {Max: staff.MaxDisplayName, Unit: "characters"},
		"staff_group_name":        {Max: staff.MaxGroupName, Unit: "characters"},
		"staff_group_description": {Max: staff.MaxDescription, Unit: "characters"},
	})
}
