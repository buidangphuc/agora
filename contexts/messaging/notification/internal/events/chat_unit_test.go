package events_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
)

func distinctCharacters(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteRune(rune(0x1EA0 + i))
	}
	return b.String()
}

func TestAChatPreviewIsTheStartOfTheMessageCountedInCharacters(t *testing.T) {
	long := distinctCharacters(121)
	for name, tc := range map[string]struct{ content, want string }{
		"empty":                            {"", ""},
		"120 multi-byte characters":        {distinctCharacters(120), distinctCharacters(120)},
		"multi-byte character at the edge": {strings.Repeat("a", 119) + "ệ", strings.Repeat("a", 119) + "ệ"},
		"150 bytes in 50 characters":       {distinctCharacters(50), distinctCharacters(50)},
		"121 characters":                   {long, strings.TrimSuffix(long, string(rune(0x1EA0+120)))},
	} {
		t.Run(name, func(t *testing.T) {
			tx := &scriptedTx{}
			m := sellerReply()
			m.Content = tc.content
			mustDeliver(t, events.NewChatHandler(&scriptedPool{tx: tx}, nil, nil), chatEnvelope(t, "evt-1", m))
			if len(tx.created) != 1 || tx.created[0].GetParams().MessageExcerpt == nil || tx.created[0].GetParams().GetMessageExcerpt() != tc.want {
				t.Fatalf("notifications = %v, want one with the excerpt %q", tx.created, tc.want)
			}
		})
	}
}

func TestACutTextIsAlwaysAValidPrefixWithinTheLimit(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := rapid.StringN(0, 60, -1).Draw(t, "text")
		limit := rapid.IntRange(0, 60).Draw(t, "limit")
		got := events.TruncateRunes(text, limit)
		if !utf8.ValidString(got) || !strings.HasPrefix(text, got) {
			t.Fatalf("%q is not a valid prefix of %q", got, text)
		}
		if n, all := utf8.RuneCountInString(got), utf8.RuneCountInString(text); n != min(all, limit) {
			t.Fatalf("%d characters of %d kept with limit %d", n, all, limit)
		}
	})
}
