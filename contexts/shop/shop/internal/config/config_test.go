package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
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
		"ENV": "local", "GRPC_PORT": "50068", "DATABASE_URL": "postgres://x/y", "KAFKA_BROKERS": "redpanda:9092",
		"UPSTREAM_AUDIT_ADDR": "audit:50066", "STORAGE_ENDPOINT": "minio:9000",
		"STORAGE_ACCESS_KEY": "minioadmin", "STORAGE_SECRET_KEY": "minioadmin",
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
	want := config.Shop{
		EventsTopic: "shop.events", IdentityTopic: "identity.events",
		ErasureGroup: "shop.erasure", ErasureDLQTopic: "identity.events.shop.dlq",
	}
	if s.Shop != want {
		t.Errorf("Shop = %+v, want %+v", s.Shop, want)
	}
	if s.Storage.Bucket != "shop-images" || s.Storage.Endpoint != "minio:9000" || s.Storage.PublicEndpoint != "" {
		t.Errorf("Storage = %+v", s.Storage)
	}
}

func TestRequiredSettings(t *testing.T) {
	for _, key := range []string{"ENV", "GRPC_PORT", "DATABASE_URL", "UPSTREAM_AUDIT_ADDR", "STORAGE_ENDPOINT", "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY"} {
		environment(t, map[string]string{key: ""})
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("without %s: %v", key, err)
		}
	}
}

func TestStrictEnvRefusesTheDefaultStorageLogin(t *testing.T) {
	environment(t, map[string]string{"ENV": "staging", "DATABASE_URL": "postgres://x/y?sslmode=require"})
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "STORAGE_ACCESS_KEY") || !strings.Contains(err.Error(), "STORAGE_SECRET_KEY") {
		t.Fatalf("err = %v, want both storage keys refused", err)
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
