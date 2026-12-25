package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
)

var evalDefaults = map[string]string{
	"EVAL_REAL_LABEL_RETENTION_DAYS": "90",
	"EVAL_MIN_GOLD_ACCURACY":         "0.8",
	"EVAL_MIN_SELF_CONSISTENCY":      "0.8",
	"EVAL_MIN_KAPPA":                 "0.4",
	"EVAL_MIN_CONTROL_SAMPLES":       "5",
	"EVAL_LANGFUSE_POLL_INTERVAL":    "1m0s",
	"EVAL_CONSENT_SWEEP_INTERVAL":    "24h0m0s",
	"EVAL_ANALYTICS_PULL_INTERVAL":   "5m0s",
	"EVAL_REVIEW_SAMPLE_RATE":        "0.05",
	"EVAL_RO_PASSWORD":               "eval_ro_local",
	"EVAL_PENDING_FEEDBACK_TTL":      "24h0m0s",
}

var evalKeys = []string{
	"EVAL_REAL_LABEL_RETENTION_DAYS", "EVAL_MIN_GOLD_ACCURACY", "EVAL_MIN_SELF_CONSISTENCY", "EVAL_MIN_KAPPA",
	"EVAL_MIN_CONTROL_SAMPLES", "EVAL_LANGFUSE_POLL_INTERVAL", "EVAL_CONSENT_SWEEP_INTERVAL",
	"EVAL_ANALYTICS_PULL_INTERVAL", "EVAL_REVIEW_SAMPLE_RATE", "EVAL_PSEUDONYM_KEY", "EVAL_USER_HMAC_KEY",
	"EVAL_RO_PASSWORD", "EVAL_RETENTION_SWEEP_INTERVAL", "EVAL_ANALYTICS_EXPORT_DIR", "EVAL_PENDING_FEEDBACK_TTL",
	"LANGFUSE_BASE_URL", "LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY", "UPSTREAM_IDENTITY_ADDR",
	"KAFKA_BROKERS", "KAFKA_IDENTITY_TOPIC",
}

func cleanEnv(t *testing.T) {
	t.Helper()
	for _, k := range sdkconfig.DeclaredEnvKeys(config.Settings{}) {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range evalKeys {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
}

func localEnv(t *testing.T) {
	t.Helper()
	cleanEnv(t)
	t.Setenv("ENV", "local")
	t.Setenv("GRPC_PORT", "50067")
	t.Setenv("DATABASE_URL", "postgres://x/y")
}

func byEnvKey(v reflect.Value, key string) (reflect.Value, bool) {
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if !f.IsExported() {
			continue
		}
		if tag, ok := f.Tag.Lookup("env"); ok {
			if k, _, _ := strings.Cut(tag, ","); k == key {
				return v.Field(i), true
			}
			continue
		}
		if got, ok := byEnvKey(v.Field(i), key); ok {
			return got, true
		}
	}
	return reflect.Value{}, false
}

func valueOf(t *testing.T, s config.Settings, key string) string {
	t.Helper()
	f, ok := byEnvKey(reflect.ValueOf(s), key)
	if !ok {
		t.Fatalf("Settings declares no field for %s", key)
	}
	return fmt.Sprint(f.Interface())
}

func TestSettingsDeclareEveryEvalVariable(t *testing.T) {
	declared := sdkconfig.DeclaredEnvKeys(config.Settings{})
	for _, k := range evalKeys {
		found := false
		for _, d := range declared {
			if d == k {
				found = true
			}
		}
		if !found {
			t.Errorf("Settings does not read %s", k)
		}
	}
}

func TestLoadAppliesEvalDefaults(t *testing.T) {
	localEnv(t)
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for k, want := range evalDefaults {
		if got := valueOf(t, s, k); got != want {
			t.Errorf("%s = %s, want default %s", k, got, want)
		}
	}
	if got := valueOf(t, s, "METRICS_PORT"); got != "9467" {
		t.Errorf("METRICS_PORT = %s, want 9467", got)
	}
}

func TestLoadReadsEvalOverrides(t *testing.T) {
	localEnv(t)
	t.Setenv("EVAL_REAL_LABEL_RETENTION_DAYS", "30")
	t.Setenv("EVAL_LANGFUSE_POLL_INTERVAL", "3s")
	t.Setenv("EVAL_REVIEW_SAMPLE_RATE", "0")
	t.Setenv("EVAL_USER_HMAC_KEY", "k-user")
	t.Setenv("EVAL_PSEUDONYM_KEY", "k-pseudo")
	t.Setenv("UPSTREAM_IDENTITY_ADDR", "identity:50053")
	t.Setenv("EVAL_PENDING_FEEDBACK_TTL", "2h")
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[string]string{
		"EVAL_REAL_LABEL_RETENTION_DAYS": "30",
		"EVAL_LANGFUSE_POLL_INTERVAL":    "3s",
		"EVAL_REVIEW_SAMPLE_RATE":        "0",
		"EVAL_USER_HMAC_KEY":             "k-user",
		"EVAL_PSEUDONYM_KEY":             "k-pseudo",
		"UPSTREAM_IDENTITY_ADDR":         "identity:50053",
		"EVAL_PENDING_FEEDBACK_TTL":      "2h0m0s",
	}
	for k, w := range want {
		if got := valueOf(t, s, k); got != w {
			t.Errorf("%s = %s, want %s", k, got, w)
		}
	}
}

func TestStrictEnvRequiresEvalKeys(t *testing.T) {
	cleanEnv(t)
	t.Setenv("ENV", "prod")
	t.Setenv("GRPC_PORT", "50067")
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("KAFKA_BROKERS", "k:9092")
	t.Setenv("LOG_KEY_FP_SECRET", "s")
	_, err := config.Load()
	if err == nil {
		t.Fatal("Load succeeded in prod without EVAL_USER_HMAC_KEY and EVAL_PSEUDONYM_KEY")
	}
	for _, k := range []string{"EVAL_USER_HMAC_KEY", "EVAL_PSEUDONYM_KEY"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("err = %v, want it to name %s", err, k)
		}
	}
}

func TestEnvExampleInSync(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", ".env.example")
	if err := sdkconfig.CheckEnvExample(path, config.Settings{}); err != nil {
		t.Fatalf("CheckEnvExample: %v", err)
	}
}

func TestLangfuseBaseURLTargetsPublishedLangfusePort(t *testing.T) {
	const want = "http://localhost:3030"
	localEnv(t)
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Langfuse.BaseURL != want {
		t.Fatalf("default LANGFUSE_BASE_URL = %q, want %q", s.Langfuse.BaseURL, want)
	}
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\nLANGFUSE_BASE_URL="+want+"\n") {
		t.Fatalf(".env.example LANGFUSE_BASE_URL is not %s", want)
	}
}

func TestEachEvalKeyIsRequiredOnItsOwnInAStrictEnv(t *testing.T) {
	const user, pseudonym = "EVAL_USER_HMAC_KEY", "EVAL_PSEUDONYM_KEY"
	for name, tc := range map[string]struct {
		env, userKey, pseudonymKey string
		missing                    []string
	}{
		"prod without the pseudonym key":  {"prod", "k-user", "", []string{pseudonym}},
		"prod without the user key":       {"prod", "", "k-pseudo", []string{user}},
		"prod with a blank user key":      {"prod", "   ", "k-pseudo", []string{user}},
		"prod with a blank pseudonym key": {"prod", "k-user", " \t", []string{pseudonym}},
		"staging without both":            {"staging", "", "", []string{user, pseudonym}},
		"prod with both":                  {"prod", "k-user", "k-pseudo", nil},
		"local without both":              {"local", "", "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			err := config.Eval{UserHMACKey: tc.userKey, PseudonymKey: tc.pseudonymKey}.ResolveFor(sdkconfig.Runtime{Env: tc.env})
			var named []string
			for _, key := range []string{user, pseudonym} {
				if err != nil && strings.Contains(err.Error(), key) {
					named = append(named, key)
				}
			}
			if (err == nil) != (tc.missing == nil) || !slices.Equal(named, tc.missing) {
				t.Errorf("err = %v, want it to name %v", err, tc.missing)
			}
		})
	}
}
