package payment_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "payment", map[string]testkit.FieldLimit{
		"account_number": {Min: payment.MinAccountDigits, Max: payment.MaxAccountDigits, Unit: "digits"},
		"account_name":   {Max: payment.MaxAccountName, Unit: "characters"},
		"bank_reference": {Max: payment.MaxBankReference, Unit: "characters"},
		"refund_note":    {Max: payment.MaxRefundNote, Unit: "characters"},
	})
}
