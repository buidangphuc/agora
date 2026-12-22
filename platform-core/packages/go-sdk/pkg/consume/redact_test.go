package consume

import (
	"strconv"
	"strings"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

func recordsWithKeys(n int, key func(i int) string) []*kgo.Record {
	recs := make([]*kgo.Record, n)
	for i := range recs {
		recs[i] = &kgo.Record{Key: []byte(key(i))}
	}
	return recs
}

func TestScrubShortKeysStaysBounded(t *testing.T) {
	s := keyScrubber{fp: orRandomFingerprinter(nil)}
	recs := recordsWithKeys(24, func(i int) string { return strconv.Itoa(i%9 + 1) })
	msg := "append batch: dial tcp 10.0.0.1:9000: i/o timeout"

	out := s.scrub(msg, recs...)
	if limit := len(msg) * len("[key_fp:0123456789ab]"); len(out) > limit {
		t.Fatalf("scrubbed message is %d bytes, want at most %d", len(out), limit)
	}
	if again := s.scrub(out, recs...); again != out {
		t.Fatalf("a second scrub changed the message: %q -> %q", out, again)
	}
}

func TestScrubReplacesLongestKeyFirst(t *testing.T) {
	s := keyScrubber{fp: orRandomFingerprinter(nil)}
	recs := []*kgo.Record{{Key: []byte("seller-1")}, {Key: []byte("seller-12")}, {Key: nil}, {Key: []byte("seller-1")}}

	got := s.scrub("seller-12 then seller-1", recs...)
	want := "[key_fp:" + s.fp.Of([]byte("seller-12")) + "] then [key_fp:" + s.fp.Of([]byte("seller-1")) + "]"
	if got != want {
		t.Fatalf("scrub = %q, want %q", got, want)
	}
	if strings.Contains(got, "seller") {
		t.Fatalf("raw key left in %q", got)
	}
}
