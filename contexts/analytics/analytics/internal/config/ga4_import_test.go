package config_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
)

func TestImportTriggerAddressMustBeALoopbackAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:9110", "127.0.0.1:19110", "[::1]:9110"} {
		localEnv(t)
		t.Setenv("GA4_IMPORT_TRIGGER_ADDR", addr)
		if _, err := config.Load(); err != nil {
			t.Errorf("Load with GA4_IMPORT_TRIGGER_ADDR=%q = %v, want no error", addr, err)
		}
	}
	for _, addr := range []string{"", ":9110", "0.0.0.0:9110", "[::]:9110", "10.0.0.5:9110", "localhost:9110", "127.0.0.1", "127.0.0.1:0"} {
		localEnv(t)
		t.Setenv("GA4_IMPORT_TRIGGER_ADDR", addr)
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), "GA4_IMPORT_TRIGGER_ADDR") {
			t.Errorf("Load with GA4_IMPORT_TRIGGER_ADDR=%q = %v, want an error that names the setting", addr, err)
		}
	}
}

func TestInvalidImportTimeIsRefusedAtStartup(t *testing.T) {
	for _, at := range []string{"25:00", "3pm", "03:99"} {
		localEnv(t)
		t.Setenv("GA4_IMPORT_AT", at)
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), "GA4_IMPORT_AT") {
			t.Errorf("Load with GA4_IMPORT_AT=%q = %v, want an error that names the setting", at, err)
		}
	}
}
