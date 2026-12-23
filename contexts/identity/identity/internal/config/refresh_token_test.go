package config_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
)

const refreshSecretKey = "REFRESH_TOKEN_HMAC_SECRET"

func committedRefreshSecret(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(refreshSecretKey + `(?:=|: )(\S+)`).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("%s does not set %s", path, refreshSecretKey)
	}
	return string(m[1])
}

func TestRefreshTokenSecretRequiredInEveryEnv(t *testing.T) {
	for _, env := range []string{"local", "production"} {
		for name, v := range map[string]string{"empty": "", "blank": strings.Repeat(" ", 40), "31 characters": strings.Repeat("s", 31)} {
			t.Run(env+" "+name, func(t *testing.T) {
				strictEnv(t, env)
				t.Setenv(refreshSecretKey, v)
				_, err := config.Load()
				mustContain(t, err, refreshSecretKey)
			})
		}
		t.Run(env+" 32 characters", func(t *testing.T) {
			strictEnv(t, env)
			t.Setenv(refreshSecretKey, strings.Repeat("s", 32))
			if got := valueByEnv(t, mustLoad(t), refreshSecretKey); got != strings.Repeat("s", 32) {
				t.Fatal("secret not bound")
			}
		})
	}
}

func TestStrictEnvRefusesDevRefreshTokenSecret(t *testing.T) {
	for _, path := range []string{"../../.env.example", "../../../../../infra/compose/services.yaml"} {
		dev := committedRefreshSecret(t, path)
		for _, env := range []string{"staging", "production"} {
			strictEnv(t, env)
			t.Setenv(refreshSecretKey, dev)
			_, err := config.Load()
			mustContain(t, err, "refusing to start", refreshSecretKey)
			if err != nil && strings.Contains(err.Error(), dev) {
				t.Fatal("the error must not contain the secret")
			}
		}
		localEnv(t)
		t.Setenv(refreshSecretKey, dev)
		mustLoad(t)
	}
}
