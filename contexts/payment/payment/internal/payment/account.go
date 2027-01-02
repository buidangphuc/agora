package payment

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MinAccountDigits = 6
	MaxAccountDigits = 19
	MaxAccountName   = 128
)

var (
	ErrAccountNumber = errors.New("account_number must be 6 to 19 digits")
	ErrAccountName   = errors.New("account_name must be 1 to 128 characters of a name without accents")
)

var accountNumberForm = regexp.MustCompile(`^[0-9]{6,19}$`)

func AccountNumber(number string) (string, error) {
	number = strings.TrimSpace(number)
	if !accountNumberForm.MatchString(number) {
		return "", ErrAccountNumber
	}
	return number, nil
}

var accentedLetters = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x00c0, Hi: 0x024f, Stride: 1},
	{Lo: 0x0300, Hi: 0x036f, Stride: 1},
	{Lo: 0x1e00, Hi: 0x1eff, Stride: 1},
}}

func AccountName(name string) (string, error) {
	plain := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'đ' || r == 'Đ':
			return 'D'
		}
		return r
	}, norm.NFD.String(name))
	plain = strings.ToUpper(strings.Join(strings.Fields(plain), " "))
	if plain == "" || utf8.RuneCountInString(plain) > MaxAccountName || strings.ContainsFunc(plain, func(r rune) bool { return unicode.Is(accentedLetters, r) }) {
		return "", ErrAccountName
	}
	return plain, nil
}
