package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
)

func TestInvalidHoldLimitsAreRefused(t *testing.T) {
	baseEnv(t, "local")
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Referral.HoldSameShopOrders != 3 || s.Referral.HoldSignupBurst != 5 {
		t.Errorf("hold limits = %d/%d, want 3/5", s.Referral.HoldSameShopOrders, s.Referral.HoldSignupBurst)
	}
	for _, c := range []struct{ key, val string }{
		{"REFERRAL_HOLD_SAME_SHOP_ORDERS", "1"},
		{"REFERRAL_HOLD_SAME_SHOP_ORDERS", "many"},
		{"REFERRAL_HOLD_SIGNUP_BURST", "1"},
		{"REFERRAL_HOLD_SIGNUP_BURST", "0"},
	} {
		t.Run(c.key+"="+c.val, func(t *testing.T) {
			baseEnv(t, "local")
			t.Setenv(c.key, c.val)
			if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), c.key) {
				t.Fatalf("err = %v, want an error naming %s", err, c.key)
			}
		})
	}
}

func TestTheAuditAddressIsRequired(t *testing.T) {
	for _, env := range []string{"local", "prod"} {
		baseEnv(t, env)
		_ = os.Unsetenv("UPSTREAM_AUDIT_ADDR")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "UPSTREAM_AUDIT_ADDR") {
			t.Errorf("%s: err = %v, want an error naming UPSTREAM_AUDIT_ADDR", env, err)
		}
	}
	compose := readFile(t, filepath.Join(serviceRoot(t), "..", "..", "..", "infra/compose/services.yaml"))
	if got, ok := composeValue(composeBlock(t, compose, "referral"), "UPSTREAM_AUDIT_ADDR"); !ok || got != "audit:50066" {
		t.Errorf("compose UPSTREAM_AUDIT_ADDR = %q, want audit:50066", got)
	}
}
