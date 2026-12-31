package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/config"
)

func environment(t *testing.T, over map[string]string) {
	t.Helper()
	for _, k := range sdkconfig.DeclaredEnvKeys(config.Settings{}) {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	base := map[string]string{
		"ENV": "local", "GRPC_PORT": "50069", "DATABASE_URL": "postgres://x/y", "KAFKA_BROKERS": "redpanda:9092",
		"UPSTREAM_AUDIT_ADDR": "audit:50066",
	}
	for k, v := range over {
		base[k] = v
	}
	for k, v := range base {
		if v != "" {
			t.Setenv(k, v)
		}
	}
}

func TestDefaults(t *testing.T) {
	environment(t, nil)
	s, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Logistics{
		EventsTopic: "logistics.events", OrderTopic: "order.events", OrderGroup: "logistics.orders",
		OrderDLQTopic: "order.events.logistics.dlq", IdentityTopic: "identity.events",
		ErasureGroup: "logistics.erasure", ErasureDLQTopic: "identity.events.logistics.dlq", StuckAfter: 72 * time.Hour,
	}
	if s.Logistics != want {
		t.Errorf("Logistics = %+v, want %+v", s.Logistics, want)
	}
}

func TestStuckAfterIsSettable(t *testing.T) {
	environment(t, map[string]string{"PARCEL_STUCK_AFTER": "1h"})
	s, err := config.Load()
	if err != nil || s.Logistics.StuckAfter != time.Hour {
		t.Fatalf("StuckAfter = %v, %v", s.Logistics.StuckAfter, err)
	}
	environment(t, map[string]string{"PARCEL_STUCK_AFTER": "0s"})
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "PARCEL_STUCK_AFTER") {
		t.Fatalf("zero accepted: %v", err)
	}
}

func TestRequiredSettings(t *testing.T) {
	for _, key := range []string{"ENV", "GRPC_PORT", "DATABASE_URL", "UPSTREAM_AUDIT_ADDR"} {
		environment(t, map[string]string{key: ""})
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("without %s: %v", key, err)
		}
	}
}

func TestEnvExampleInSync(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	if err := sdkconfig.CheckEnvExample(filepath.Join(filepath.Dir(file), "..", "..", ".env.example"), config.Settings{}); err != nil {
		t.Fatal(err)
	}
}
