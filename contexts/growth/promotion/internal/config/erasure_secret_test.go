package config_test

import (
	"os"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/config"
)

const tombstoneKey = "ERASURE_TOMBSTONE_SECRET"

func loadedTombstoneSecret(t *testing.T) string {
	t.Helper()
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	secret, ok := settingByEnvKey(t, s, tombstoneKey).(string)
	if !ok {
		t.Fatalf("%s is not a string setting", tombstoneKey)
	}
	return secret
}

func TestTombstoneSecretHasALocalDefaultAndReadsTheVariable(t *testing.T) {
	localEnv(t)
	t.Setenv(tombstoneKey, "")
	unset(t, tombstoneKey)
	if got := loadedTombstoneSecret(t); got == "" {
		t.Error("no local default: erased users would be remembered under an empty key")
	}
	t.Setenv(tombstoneKey, "from-env")
	if got := loadedTombstoneSecret(t); got != "from-env" {
		t.Errorf("secret = %q, want the value of %s", got, tombstoneKey)
	}
}

func TestEmptyTombstoneSecretIsRefused(t *testing.T) {
	for _, value := range []string{"", "   "} {
		localEnv(t)
		t.Setenv(tombstoneKey, value)
		_, err := config.Load()
		mustErrNaming(t, err, tombstoneKey)
	}
}

func TestStrictEnvRequiresTombstoneSecret(t *testing.T) {
	for _, env := range []string{"staging", "prod"} {
		t.Run(env, func(t *testing.T) {
			localEnv(t)
			t.Setenv("ENV", env)
			t.Setenv("KAFKA_BROKERS", "kafka:9092")
			t.Setenv(tombstoneKey, "")
			if err := os.Unsetenv(tombstoneKey); err != nil {
				t.Fatal(err)
			}
			_, err := config.Load()
			mustErrNaming(t, err, tombstoneKey)
			t.Setenv(tombstoneKey, "strict-secret")
			if got := loadedTombstoneSecret(t); got != "strict-secret" {
				t.Errorf("secret = %q", got)
			}
		})
	}
}

func TestComposeSetsTombstoneSecret(t *testing.T) {
	block := composeServiceBlock(t, repoFile(t, "infra/compose/services.yaml"), "promotion")
	if v, ok := composeEnv(block, tombstoneKey); !ok || v == "" {
		t.Errorf("compose promotion %s = %q (set=%v), want a local value", tombstoneKey, v, ok)
	}
}
