package store

import (
	"strings"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	keywordFlagPrefix = "keyword:"
	aiFlagPrefix      = "ai:"
	aiUnreadableFlag  = "ai:unparseable"
	unknownFlag       = "unknown"
)

// ScreenFlag is one finding of the listing screen: a prohibited keyword, a reason named by the AI
// (enumtext form of ModerationReason) or an unreadable AI answer. The zero value is a finding that
// this build does not know.
type ScreenFlag struct {
	Keyword    string
	Reason     string
	Unreadable bool
}

func (f ScreenFlag) text() string {
	switch {
	case f.Keyword != "":
		return keywordFlagPrefix + f.Keyword
	case f.Reason != "":
		return aiFlagPrefix + f.Reason
	case f.Unreadable:
		return aiUnreadableFlag
	}
	return unknownFlag
}

func screenFlagOf(text string) ScreenFlag {
	if text == aiUnreadableFlag {
		return ScreenFlag{Unreadable: true}
	}
	if keyword, ok := strings.CutPrefix(text, keywordFlagPrefix); ok {
		return ScreenFlag{Keyword: keyword}
	}
	if reason, ok := strings.CutPrefix(text, aiFlagPrefix); ok {
		if _, known := enumtext.Parse[listingv1.ModerationReason](reason); known {
			return ScreenFlag{Reason: reason}
		}
	}
	return ScreenFlag{}
}

func screenFlagTexts(flags []ScreenFlag) []string {
	out := make([]string, 0, len(flags))
	for _, f := range flags {
		out = append(out, f.text())
	}
	return out
}
