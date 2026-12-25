// Package textcheck refuses public texts that hold contact details or a word of
// words.txt. It never returns the text, so that no caller logs it by accident.
package textcheck

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

//go:embed words.txt
var wordList string

var words = func() map[string]bool {
	set := map[string]bool{}
	for word := range strings.FieldsSeq(norm.NFC.String(wordList)) {
		set[word] = true
	}
	return set
}()

const sep = `[ .()\-]{0,3}`

var (
	link  = regexp.MustCompile(`https?://|\bwww\.|[a-z0-9]\.(?:com|vn|net|org)\b|[a-z0-9]\.[a-z]{2,}/[a-z0-9]`)
	email = regexp.MustCompile(`[a-z0-9._%+\-]+@[a-z0-9\-]+\.[a-z]{2,}`)
	date  = regexp.MustCompile(`\b\d{1,2}[./\-]\d{1,2}[./\-]20\d\d\b`)
	// A mobile number has 9 digits after the 0 or 84, a landline 10 that start with 2.
	phone = regexp.MustCompile(`(?:(?:\+|00)?84` + sep + `0?|0)` + sep +
		`(?:2(?:` + sep + `\d){9}|[35789](?:` + sep + `\d){8})`)
	contactWord = regexp.MustCompile(`(?:^|[^\pL])(?:sđt|sdt|đt|dt|tel|phone|zalo|call|lh|ib|gọi)$`)
)

// Refused reports whether text holds a phone number, a link, an email address or
// a listed word.
func Refused(text string) bool {
	text = strings.ToLower(norm.NFKC.String(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)))
	return link.MatchString(text) || email.MatchString(text) || hasWord(text) || hasPhone(date.ReplaceAllString(text, "#"))
}

func hasWord(text string) bool {
	for word := range strings.FieldsFuncSeq(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if words[word] {
			return true
		}
	}
	return false
}

// hasPhone skips a match inside a longer code: digits on either side, a letter
// behind it, or letters before it that are no contact word ("DH0912345678").
func hasPhone(text string) bool {
	for start := 0; start < len(text); {
		at := phone.FindStringIndex(text[start:])
		if at == nil {
			return false
		}
		before, after := text[:start+at[0]], text[start+at[1]:]
		if !partOfCode(before, after) {
			return true
		}
		start += at[0] + 1
	}
	return false
}

func partOfCode(before, after string) bool {
	next, _ := utf8.DecodeRuneInString(after)
	prev, _ := utf8.DecodeLastRuneInString(before)
	if unicode.IsLetter(next) || unicode.IsDigit(next) || unicode.IsDigit(prev) {
		return true
	}
	return unicode.IsLetter(prev) && !contactWord.MatchString(before)
}
