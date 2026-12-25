package config_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
)

func TestFlagThresholdDefaults(t *testing.T) {
	localEnv(t)
	s := mustLoad(t)
	if s.CodRefundFlagWindow() != 720*time.Hour || s.CodFlag.MinOrders != 5 || s.CodFlag.Percent != 20 {
		t.Fatalf("threshold = %s, %d orders, %d %%", s.CodRefundFlagWindow(), s.CodFlag.MinOrders, s.CodFlag.Percent)
	}
}

func TestInvalidFlagThresholdStopsTheStart(t *testing.T) {
	for key, values := range map[string][]string{
		"COD_REFUND_FLAG_WINDOW":  {"0s", "-1h", "30 days"},
		"COD_REFUND_FLAG_MIN":     {"0", "-1", "five"},
		"COD_REFUND_FLAG_PERCENT": {"0", "101", "20%"},
	} {
		for _, bad := range values {
			t.Run(key+"="+bad, func(t *testing.T) {
				localEnv(t)
				t.Setenv(key, bad)
				_, err := config.Load()
				mustErrNaming(t, err, key)
			})
		}
	}
}
