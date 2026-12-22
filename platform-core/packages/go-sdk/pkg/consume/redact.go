package consume

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

func orRandomFingerprinter(f *kafkax.Fingerprinter) *kafkax.Fingerprinter {
	if f != nil {
		return f
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("consume: no randomness: " + err.Error())
	}
	f, _ = kafkax.NewFingerprinter(hex.EncodeToString(b))
	return f
}

type keyScrubber struct {
	fp *kafkax.Fingerprinter
}

func (s keyScrubber) fingerprints(recs ...*kgo.Record) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, r := range recs {
		fp := s.fp.Of(r.Key)
		if _, ok := seen[fp]; !ok {
			seen[fp] = struct{}{}
			out = append(out, fp)
		}
	}
	return out
}

func (s keyScrubber) scrub(msg string, recs ...*kgo.Record) string {
	masks := make(map[string]string, 2*len(recs))
	keys := make([]string, 0, len(recs))
	markers := make([]string, 0, len(recs))
	for _, r := range recs {
		k := string(r.Key)
		if _, seen := masks[k]; seen || k == "" {
			continue
		}
		marker := "[key_fp:" + s.fp.Of(r.Key) + "]"
		masks[k], masks[marker] = marker, marker
		keys = append(keys, k)
		markers = append(markers, marker)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	return maskAll(msg, append(markers, keys...), masks)
}

func maskAll(text string, targets []string, masks map[string]string) string {
	for i, target := range targets {
		if !strings.Contains(text, target) {
			continue
		}
		parts := strings.Split(text, target)
		for j := range parts {
			parts[j] = maskAll(parts[j], targets[i+1:], masks)
		}
		return strings.Join(parts, masks[target])
	}
	return text
}

type scrubbedError string

func (e scrubbedError) Error() string { return string(e) }

type scrubbedWrap struct {
	msg   string
	cause error
}

func (e scrubbedWrap) Error() string { return e.msg }
func (e scrubbedWrap) Unwrap() error { return e.cause }
