package payment_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
)

func TestAnAccountHolderNameHasOneSpelling(t *testing.T) {
	for in, want := range map[string]string{
		"Nguyễn Văn  An":         "NGUYEN VAN AN",
		"  đặng thị Đào\t":       "DANG THI DAO",
		"NGUYEN VAN AN":          "NGUYEN VAN AN",
		strings.Repeat("a", 128): strings.Repeat("A", 128),
		"Nguye\u0302\u0303n":     "NGUYEN",
		"CONG TY TNHH A&B (VN).": "CONG TY TNHH A&B (VN).",
	} {
		if got, err := payment.AccountName(in); err != nil || got != want {
			t.Errorf("AccountName(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", strings.Repeat("a", 129), "Søren", "Łukasz"} {
		if got, err := payment.AccountName(in); err == nil {
			t.Errorf("AccountName(%q) = %q, want an error", in, got)
		}
	}
}

func TestAnAccountNumberIsSixToNineteenDigits(t *testing.T) {
	for _, in := range []string{"123456", " 0123456789 ", strings.Repeat("9", 19)} {
		if got, err := payment.AccountNumber(in); err != nil || got != strings.TrimSpace(in) {
			t.Errorf("AccountNumber(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "12345", strings.Repeat("9", 20), "12345a", "123 456", "١٢٣٤٥٦"} {
		if _, err := payment.AccountNumber(in); err == nil {
			t.Errorf("AccountNumber(%q) passed", in)
		}
	}
}

func TestABankReferenceHasOneSpelling(t *testing.T) {
	if got, err := payment.BankReference(" ft 26\t001 "); err != nil || got != "FT26001" {
		t.Errorf("BankReference = %q, %v, want FT26001", got, err)
	}
	if got, err := payment.BankReference("ft-26.001/a_#"); err != nil || got != "FT26001A" {
		t.Errorf("BankReference = %q, %v, want FT26001A", got, err)
	}
	for _, in := range []string{"---", "Đ1", "FT１"} {
		if got, err := payment.BankReference(in); err == nil {
			t.Errorf("BankReference(%q) = %q, want a refusal", in, got)
		}
	}
}
