package identity

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const (
	MaxDisplayName   = 40
	MaxRecipientName = 80
	MaxStreet        = 200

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
	return normalizeLine(raw, "display_name", MaxDisplayName)
}

func NormalizeRecipientName(raw string) (string, error) {
	return requiredLine(raw, "recipient_name", MaxRecipientName)
}

func NormalizeStreet(raw string) (string, error) {
	return requiredLine(raw, "street", MaxStreet)
}

func requiredLine(raw, field string, limit int) (string, error) {
	line, err := normalizeLine(raw, field, limit)
	if err == nil && line == "" {
		return "", &FieldError{Field: field}
	}
	return line, err
}

func normalizeLine(raw, field string, limit int) (string, error) {
	line := strings.TrimSpace(raw)
	if !utf8.ValidString(line) || utf8.RuneCountInString(line) > limit || strings.ContainsFunc(raw, unicode.IsControl) ||
		strings.ContainsFunc(line, func(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }) {
		return "", &FieldError{Field: field}
	}
	return line, nil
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
