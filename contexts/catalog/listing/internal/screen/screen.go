// Package screen is the keyword screener for listing moderation: it reports
// which prohibited terms appear in a text as whole words. Case, spaces and
// punctuation are ignored; accents count when both sides have them.
package screen

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const toneMarks = "\u0300\u0301\u0303\u0309\u0323"

//go:embed terms.txt
var embeddedTerms string

// Screener matches text against a fixed list of prohibited terms.
type Screener struct {
	terms []string // as listed
	words [][]word // parallel to terms
}

// New builds a Screener from the terms file at path; an empty path uses the
// embedded list. A missing or unreadable file is an error naming the path.
func New(path string) (*Screener, error) {
	content := embeddedTerms
	if path != "" {
		b, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, fmt.Errorf("screen terms file %s: %w", path, err)
		}
		content = string(b)
	}
	s := &Screener{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		w := wordsOf(line)
		if len(w) == 0 {
			continue
		}
		s.terms = append(s.terms, line)
		s.words = append(s.words, w)
	}
	return s, nil
}

// Len is the number of loaded terms.
func (s *Screener) Len() int { return len(s.terms) }

// Terms returns the loaded terms as listed.
func (s *Screener) Terms() []string { return append([]string(nil), s.terms...) }

// Match returns each term (as listed) found in text, once, in list order.
func (s *Screener) Match(text string) []string {
	words := wordsOf(text)
	var out []string
	for i, term := range s.words {
		if contains(words, term) {
			out = append(out, s.terms[i])
		}
	}
	return out
}

type word struct{ accented, plain string }

func contains(text, term []word) bool {
	for i := 0; i+len(term) <= len(text); i++ {
		if same(text[i:i+len(term)], term) {
			return true
		}
	}
	return false
}

func same(typed, term []word) bool {
	exact := true
	for i := range term {
		if typed[i].plain != term[i].plain {
			return false
		}
		exact = exact && typed[i].accented == term[i].accented
	}
	return exact || withoutAccents(typed) || withoutAccents(term)
}

func withoutAccents(words []word) bool {
	return !slices.ContainsFunc(words, func(w word) bool { return w.accented != w.plain })
}

func wordsOf(text string) []word {
	fields := strings.FieldsFunc(norm.NFD.String(strings.ToLower(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
	words := make([]word, 0, len(fields))
	for _, f := range fields {
		var letters, tones, plain strings.Builder
		for _, r := range f {
			switch {
			case strings.ContainsRune(toneMarks, r):
				tones.WriteRune(r)
			case unicode.IsMark(r):
				letters.WriteRune(r)
			case r == 'đ':
				letters.WriteRune(r)
				plain.WriteRune('d')
			default:
				letters.WriteRune(r)
				plain.WriteRune(r)
			}
		}
		words = append(words, word{accented: letters.String() + tones.String(), plain: plain.String()})
	}
	return words
}
