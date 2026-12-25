package config_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/config"
)

func TestTheXuReviewLimitsAreChecked(t *testing.T) {
	load := func(percent, minimum string) (config.Settings, error) {
		localEnv(t)
		t.Setenv("PAYOUT_XU_REVIEW_PERCENT", percent)
		t.Setenv("PAYOUT_XU_REVIEW_MIN", minimum)
		return config.Load()
	}
	for _, tc := range []struct{ percent, minimum, names string }{
		{"0", "1", "PAYOUT_XU_REVIEW_PERCENT"}, {"101", "1", "PAYOUT_XU_REVIEW_PERCENT"}, {"30", "-1", "PAYOUT_XU_REVIEW_MIN"},
	} {
		if _, err := load(tc.percent, tc.minimum); err == nil || !strings.Contains(err.Error(), tc.names) {
			t.Errorf("%s and %s: %v, want an error that names %s", tc.percent, tc.minimum, err, tc.names)
		}
	}
	s, err := load("100", "0")
	if err != nil || s.XuReview.Percent != 100 || s.XuReview.Min != 0 {
		t.Errorf("the outer limits: %+v, %v", s.XuReview, err)
	}
	if s, err = load("", ""); err != nil || s.XuReview.Percent != 30 || s.XuReview.Min != 1000000 {
		t.Errorf("the defaults: %+v, %v, want 30 and 1000000", s.XuReview, err)
	}
}
