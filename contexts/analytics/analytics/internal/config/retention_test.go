package config_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
)

func TestTrackingRetentionMonths(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		localEnv(t)
		if got := mustLoad(t).Tracking.RetentionMonths; got != 13 {
			t.Fatalf("RetentionMonths = %d, want 13", got)
		}
	})
	for _, v := range []string{"0", "-1"} {
		t.Run(v, func(t *testing.T) {
			localEnv(t)
			t.Setenv("TRACKING_RETENTION_MONTHS", v)
			_, err := config.Load()
			mustErrNaming(t, err, "TRACKING_RETENTION_MONTHS")
		})
	}
}
