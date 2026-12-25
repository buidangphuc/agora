package config_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/config"
)

func TestTheHoldWindowBoundaryAndBlanks(t *testing.T) {
	cases := map[string]struct {
		days, window string
		want         time.Duration
		refused      bool
	}{
		"exactly 3650 days":              {window: "87600h", want: 3650 * 24 * time.Hour},
		"one second above 3650 days":     {window: "87600h0m1s", refused: true},
		"blanks around a window":         {window: " 20s ", want: 20 * time.Second},
		"a blank window leaves the days": {days: "3", window: "   ", want: 3 * 24 * time.Hour},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			localEnv(t)
			if tc.days != "" {
				t.Setenv("PAYOUT_HOLD_DAYS", tc.days)
			}
			t.Setenv("PAYOUT_HOLD_WINDOW", tc.window)
			s, err := config.Load()
			if tc.refused {
				mustErrNaming(t, err, "PAYOUT_HOLD_WINDOW")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s.Payout.Window != tc.want {
				t.Fatalf("window = %s, want %s", s.Payout.Window, tc.want)
			}
		})
	}
}

func TestABlankUpstreamAddressRefusesToStart(t *testing.T) {
	for _, key := range []string{"UPSTREAM_ORDER_ADDR", "UPSTREAM_AUDIT_ADDR"} {
		t.Run(key, func(t *testing.T) {
			localEnv(t)
			t.Setenv(key, "   ")
			_, err := config.Load()
			mustErrNaming(t, err, key)
		})
	}
}
