package enumtext_test

import (
	"testing"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestEveryNamedValueHasItsOwnTextAndComesBack(t *testing.T) {
	values := listingv1.ModerationReason(0).Descriptor().Values()
	seen := map[string]bool{}
	for i := range values.Len() {
		value := listingv1.ModerationReason(values.Get(i).Number())
		if value == listingv1.ModerationReason_MODERATION_REASON_UNSPECIFIED {
			continue
		}
		text := enumtext.Of(value)
		if text == "" || seen[text] {
			t.Errorf("%s has the text %q", value, text)
		}
		seen[text] = true
		if back, ok := enumtext.Parse[listingv1.ModerationReason](text); !ok || back != value {
			t.Errorf("Parse(%q) = %s, %v, want %s", text, back, ok, value)
		}
	}
	if !seen["prohibited_item"] {
		t.Errorf("texts are %v, want lower case names without the prefix of the enum", seen)
	}
}

func TestAnUnspecifiedOrUnknownNumberHasNoText(t *testing.T) {
	for _, value := range []listingv1.ModerationReason{0, 99, -1} {
		if text := enumtext.Of(value); text != "" {
			t.Errorf("Of(%d) = %q, want no text", value, text)
		}
	}
}

func TestATextOutsideTheSetIsRefused(t *testing.T) {
	for _, text := range []string{"", "unspecified", "UNSPECIFIED", "fraud", "Scam", " scam", "MODERATION_REASON_SCAM"} {
		if value, ok := enumtext.Parse[listingv1.ModerationReason](text); ok || value != 0 {
			t.Errorf("Parse(%q) = %s, %v, want a refusal", text, value, ok)
		}
	}
}
