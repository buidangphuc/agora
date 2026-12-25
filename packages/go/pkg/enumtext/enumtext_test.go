package enumtext_test

import (
	"testing"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestEveryNamedValueHasItsOwnTextAndComesBack(t *testing.T) {
	values := promotionv1.VoucherRefusal(0).Descriptor().Values()
	seen := map[string]bool{}
	for i := range values.Len() {
		value := promotionv1.VoucherRefusal(values.Get(i).Number())
		if value == promotionv1.VoucherRefusal_VOUCHER_REFUSAL_UNSPECIFIED {
			continue
		}
		text := enumtext.Of(value)
		if text == "" || seen[text] {
			t.Errorf("%s has the text %q", value, text)
		}
		seen[text] = true
		if back, ok := enumtext.Parse[promotionv1.VoucherRefusal](text); !ok || back != value {
			t.Errorf("Parse(%q) = %s, %v, want %s", text, back, ok, value)
		}
	}
	if !seen["below_min_spend"] {
		t.Errorf("texts are %v, want lower case names without the prefix of the enum", seen)
	}
}

func TestAnUnspecifiedOrUnknownNumberHasNoText(t *testing.T) {
	for _, value := range []promotionv1.VoucherRefusal{0, 99, -1} {
		if text := enumtext.Of(value); text != "" {
			t.Errorf("Of(%d) = %q, want no text", value, text)
		}
	}
}

func TestATextOutsideTheSetIsRefused(t *testing.T) {
	for _, text := range []string{"", "unspecified", "UNSPECIFIED", "fraud", "Expired", " expired", "VOUCHER_REFUSAL_EXPIRED"} {
		if value, ok := enumtext.Parse[promotionv1.VoucherRefusal](text); ok || value != 0 {
			t.Errorf("Parse(%q) = %s, %v, want a refusal", text, value, ok)
		}
	}
}
