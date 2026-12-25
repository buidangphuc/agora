package identity_test

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestNormalizePhoneSpellings(t *testing.T) {
	for _, spelling := range []string{
		"0912345678", "84912345678", "+84912345678", "0084912345678",
		" 0912 345 678 ", "0912.345.678", "0912-345-678", "+84 (91) 234-5678", "(0912) 345.678",
	} {
		if got, err := identity.NormalizePhone(spelling); err != nil || got != "+84912345678" {
			t.Errorf("%q = %q, %v, want +84912345678", spelling, got, err)
		}
	}
	if got, err := identity.NormalizePhone("0841234567"); err != nil || got != "+84841234567" {
		t.Errorf("a national number that starts with 084 = %q, %v", got, err)
	}
}

func TestNormalizePhoneRefusals(t *testing.T) {
	for name, in := range map[string]string{
		"empty": "", "landline": "02438123456", "foreign": "+12025550100", "short": "091234567", "long": "09123456789",
		"letters": "09123456ab", "unused prefix": "0612345678", "two prefixes": "+840912345678", "other digits": "٠٩١٢٣٤٥٦٧٨", "bare": "912345678",
	} {
		if got, err := identity.NormalizePhone(in); !errors.Is(err, &identity.FieldError{Field: "phone"}) || got != "" {
			t.Errorf("%s: %q, %v, want an invalid phone", name, got, err)
		}
	}
}

func TestNormalizePhoneIsIdempotent_Property(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		national := rapid.StringMatching(`[35789][0-9]{8}`).Draw(rt, "national")
		prefix := rapid.SampledFrom([]string{"0", "84", "+84", "0084"}).Draw(rt, "prefix")
		cut := rapid.IntRange(0, len(national)).Draw(rt, "cut")
		separator := rapid.SampledFrom([]string{"", " ", ".", "-"}).Draw(rt, "separator")
		once, err := identity.NormalizePhone(prefix + national[:cut] + separator + national[cut:])
		if err != nil || once != "+84"+national {
			rt.Fatalf("normalised = %q, %v, want +84%s", once, err, national)
		}
		if twice, err := identity.NormalizePhone(once); err != nil || twice != once {
			rt.Fatalf("again = %q, %v, want %q", twice, err, once)
		}
	})
}

func TestParseLoginID(t *testing.T) {
	for in, want := range map[string]struct {
		login store.LoginID
		key   string
	}{
		"0912 345 678":     {store.LoginID{Phone: "+84912345678"}, "+84912345678"},
		" An@Example.COM ": {store.LoginID{Email: "an@example.com"}, "an@example.com"},
		"an@":              {store.LoginID{}, "an@"},
		" Alice ":          {store.LoginID{}, "alice"},
		"":                 {store.LoginID{}, ""},
	} {
		if login, key := identity.ParseLoginID(in); login != want.login || key != want.key {
			t.Errorf("%q = %+v, %q, want %+v, %q", in, login, key, want.login, want.key)
		}
	}
}

func TestNormalizeDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"  An ": "An", "A": "A", "": "", "   ": "", strings.Repeat("ệ", 40): strings.Repeat("ệ", 40), "Chị Bảy 🌸": "Chị Bảy 🌸",
	} {
		if got, err := identity.NormalizeDisplayName(in); err != nil || got != want {
			t.Errorf("%q = %q, %v, want %q", in, got, err, want)
		}
	}
	for name, in := range map[string]string{
		"41 characters": strings.Repeat("a", 41), "line break": "An\nBình", "bidi override": "An\u202eaB", "broken UTF-8": "An\xff",
	} {
		if _, err := identity.NormalizeDisplayName(in); !errors.Is(err, &identity.FieldError{Field: "display_name"}) {
			t.Errorf("%s: err = %v, want an invalid display name", name, err)
		}
	}
}

func TestLoginHintMasksTheLogin(t *testing.T) {
	for _, c := range []struct {
		user store.User
		want string
	}{
		{store.User{Phone: "+84912345678", Email: "an@example.com"}, "••••••678"},
		{store.User{Email: "an.nguyen@example.com"}, "a••••••@example.com"},
		{store.User{}, ""},
	} {
		if got := identity.LoginHint(c.user); got != c.want {
			t.Errorf("hint = %q, want %q", got, c.want)
		}
	}
}
