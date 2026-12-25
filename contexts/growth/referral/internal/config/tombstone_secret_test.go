package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
)

const tombstoneKey = "ERASURE_TOMBSTONE_SECRET"

func TestMain(m *testing.M) {
	if err := os.Setenv(tombstoneKey, "config-test-secret"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func unsetTombstoneSecret(t *testing.T) {
	t.Helper()
	t.Setenv(tombstoneKey, "")
	if err := os.Unsetenv(tombstoneKey); err != nil {
		t.Fatal(err)
	}
}

func refusedForTombstoneSecret(t *testing.T) {
	t.Helper()
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), tombstoneKey) {
		t.Fatalf("err = %v, want an error naming %s", err, tombstoneKey)
	}
}

func TestTombstoneSecretIsDeclaredAndOptionalOnlyLocally(t *testing.T) {
	if !slices.Contains(sdkconfig.DeclaredEnvKeys(config.Settings{}), tombstoneKey) {
		t.Errorf("%s is not declared in the settings", tombstoneKey)
	}
	baseEnv(t, "local")
	unsetTombstoneSecret(t)
	if _, err := config.Load(); err != nil {
		t.Errorf("a local ENV without %s: %v", tombstoneKey, err)
	}
	for _, env := range []string{"staging", "prod"} {
		t.Run(env, func(t *testing.T) {
			baseEnv(t, env)
			t.Setenv("KAFKA_BROKERS", "broker:9092")
			unsetTombstoneSecret(t)
			refusedForTombstoneSecret(t)
			t.Setenv(tombstoneKey, "strict-secret")
			if _, err := config.Load(); err != nil {
				t.Fatalf("strict ENV with the secret: %v", err)
			}
		})
	}
}

func TestEmptyTombstoneSecretIsRefused(t *testing.T) {
	for _, value := range []string{"", "   "} {
		baseEnv(t, "local")
		t.Setenv(tombstoneKey, value)
		refusedForTombstoneSecret(t)
	}
}

func TestComposeSetsTombstoneSecret(t *testing.T) {
	compose := readFile(t, filepath.Join(serviceRoot(t), "..", "..", "..", "infra/compose/services.yaml"))
	if v, ok := composeValue(composeBlock(t, compose, "referral"), tombstoneKey); !ok || v == "" {
		t.Errorf("compose referral %s = %q (set=%v), want a local value", tombstoneKey, v, ok)
	}
}
