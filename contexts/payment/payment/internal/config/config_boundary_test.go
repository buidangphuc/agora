package config_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/config"
)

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
