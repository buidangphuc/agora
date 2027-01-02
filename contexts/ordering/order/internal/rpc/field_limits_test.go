package rpc

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "order", map[string]testkit.FieldLimit{
		"goodwill_note": {Max: maxGoodwillNoteChars, Unit: "characters"},
		"cash_note":     {Max: maxCashNoteChars, Unit: "characters"},
		"cod_flag_note": {Max: maxCodFlagNoteChars, Unit: "characters"},
		"claim_note":    {Max: store.MaxClaimNote, Unit: "characters"},
	})
}
