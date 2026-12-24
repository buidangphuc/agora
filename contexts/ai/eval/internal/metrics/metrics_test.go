package metrics_test

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
)

func passRates(m *metrics.Metrics) []string {
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	var out []string
	for line := range strings.Lines(rec.Body.String()) {
		if rest, ok := strings.CutPrefix(line, "eval_l1_pass_rate{"); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

func TestTheLatestRunDecidesThePassRateOfItsFeatureOnly(t *testing.T) {
	type run struct {
		feature       string
		passed, total int32
	}
	for name, tc := range map[string]struct {
		runs []run
		want []string
	}{
		"a run that tested nothing removes the old rate": {[]run{{"price", 18, 20}, {"price", 0, 0}}, nil},
		"the rate of another feature stays": {
			[]run{{"price", 18, 20}, {"stock", 5, 10}, {"price", 0, 0}}, []string{`feature="stock"} 0.5`},
		},
		"a run where all failed has rate 0": {[]run{{"price", 0, 20}}, []string{`feature="price"} 0`}},
		"a later run replaces the rate":     {[]run{{"price", 20, 20}, {"price", 10, 20}}, []string{`feature="price"} 0.5`}},
	} {
		t.Run(name, func(t *testing.T) {
			m := metrics.New()
			for _, r := range tc.runs {
				m.SetPassRate(r.feature, r.passed, r.total)
			}
			if got := passRates(m); !slices.Equal(got, tc.want) {
				t.Errorf("pass rates = %q, want %q", got, tc.want)
			}
		})
	}
}
