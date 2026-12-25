package identity

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const (
	maxDisplayName = 40

	nationalPhoneDigits = 9
	phoneSeparators     = " .-()"
	mask                = "••••••"
)

var phonePattern = regexp.MustCompile(`^\+84[35789][0-9]{8}$`)

func NormalizePhone(raw string) (string, error) {
	digits := strings.Map(func(r rune) rune {
		if strings.ContainsRune(phoneSeparators, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	for _, prefix := range []string{"+84", "0084", "84", "0"} {
		if rest, ok := strings.CutPrefix(digits, prefix); ok && len(rest) == nationalPhoneDigits {
			digits = "+84" + rest
			break
		}
	}
	if !phonePattern.MatchString(digits) {
		return "", &FieldError{Field: "phone"}
	}
	return digits, nil
}

func ParseLoginID(raw string) (login store.LoginID, key string) {
	key = strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(key, "@") {
		if _, err := NormalizeEmail(key); err != nil {
			return store.LoginID{}, key
		}
		return store.LoginID{Email: key}, key
	}
	phone, err := NormalizePhone(key)
	if err != nil {
		return store.LoginID{}, key
	}
	return store.LoginID{Phone: phone}, phone
}

func NormalizeDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxDisplayName ||
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) {
		return "", &FieldError{Field: "display_name"}
	}
	return name, nil
}

func LoginHint(u store.User) string {
	if len(u.Phone) > 3 {
		return mask + u.Phone[len(u.Phone)-3:]
	}
	if local, domain, ok := strings.Cut(u.Email, "@"); ok && local != "" {
		return local[:1] + mask + "@" + domain
	}
	return ""
}

func accountLabel(u store.User) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return LoginHint(u)
}
