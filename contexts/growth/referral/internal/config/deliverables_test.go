package config_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
)

// Deliverables of tasks 1.5 (.env.example), 1.6 (compose), 1.7 (gitops).
// Red until those tasks land; not part of task 1.1 green.

func TestMakefileUsesSharedFiles(t *testing.T) {
	// scenario: The Makefile uses the shared files
	root := serviceRoot(t)
	for _, p := range []string{"Makefile", ".golangci.yml", "make"} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s must not exist", p)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestEnvExampleInSync(t *testing.T) {
	// scenario: The env example matches the settings
	path := filepath.Join(serviceRoot(t), ".env.example")
	if err := sdkconfig.CheckEnvExample(path, config.Settings{}); err != nil {
		t.Fatalf("CheckEnvExample: %v", err)
	}
	body := readFile(t, path)
	if strings.Contains(body, "DATABASE_ENABLED") {
		t.Error(".env.example still contains DATABASE_ENABLED")
	}
	for _, k := range []string{"KAFKA_BROKERS", "OUTBOX_POLL_INTERVAL", "REFERRAL_REWARD_XU", "REFERRAL_DAILY_CAP", "REFERRAL_LIFETIME_CAP", "REFERRAL_CAP_TIMEZONE", "REFERRAL_EVENTS_TOPIC", "REFERRAL_ORDER_DLQ_TOPIC"} {
		if !regexp.MustCompile(`(?m)^` + k + `=`).MatchString(body) {
			t.Errorf(".env.example lacks %s", k)
		}
	}
}

func composeBlock(t *testing.T, compose, name string) string {
	t.Helper()
	lines := strings.Split(compose, "\n")
	start := -1
	for i, l := range lines {
		if l == "  "+name+":" {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("infra/compose/services.yaml has no service %s", name)
	}
	end := len(lines)
	next := regexp.MustCompile(`^  [A-Za-z0-9_-]+:\s*$`)
	for i := start + 1; i < len(lines); i++ {
		if next.MatchString(lines[i]) {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func TestDeployFilesCarryNoRemovedFlag(t *testing.T) {
	// scenario: Compose and gitops carry no removed flag
	repo := filepath.Join(serviceRoot(t), "..", "..", "..")

	block := composeBlock(t, readFile(t, filepath.Join(repo, "infra/compose/services.yaml")), "referral")
	if strings.Contains(block, "DATABASE_ENABLED") {
		t.Error("compose referral still sets DATABASE_ENABLED")
	}
	anyEnabled := regexp.MustCompile(`[A-Z][A-Z0-9_]*_ENABLED`)
	allowedEnabled := map[string]bool{"OTEL_ENABLED": true, "GRPC_REFLECTION_ENABLED": true}
	for _, want := range []string{"*go-kafka-env", "GRPC_PORT:"} {
		if !strings.Contains(block, want) {
			t.Errorf("compose referral lacks %s", want)
		}
	}

	files := map[string]string{
		"service": filepath.Join(repo, "infra/gitops", "services", "referral.yaml"),
		"dev":     filepath.Join(repo, "infra/gitops", "envs", "dev", "values.yaml"),
	}
	envKey := regexp.MustCompile(`(?m)^\s*ENV:\s*["']?[A-Za-z]+["']?\s*(#.*)?$`)
	portKey := regexp.MustCompile(`(?m)^\s*GRPC_PORT:\s*["']?50062["']?\s*(#.*)?$`)
	liveness := regexp.MustCompile(`(?m)^\s*livenessService:\s*["']?liveness["']?\s*(#.*)?$`)
	for _, f := range anyEnabled.FindAllString(block, -1) {
		if !allowedEnabled[f] {
			t.Errorf("compose referral sets removed flag %s", f)
		}
	}
	for name, path := range files {
		content := readFile(t, path)
		for _, f := range anyEnabled.FindAllString(content, -1) {
			if !allowedEnabled[f] {
				t.Errorf("%s: contains removed flag %s", name, f)
			}
		}
		if strings.Contains(content, "DATABASE_ENABLED") {
			t.Errorf("%s: contains DATABASE_ENABLED", name)
		}
		switch name {
		case "service":
			if !portKey.MatchString(content) {
				t.Errorf("%s: must set GRPC_PORT: 50062", name)
			}
			if !liveness.MatchString(content) {
				t.Errorf("%s: must set probes.livenessService to liveness", name)
			}
		case "dev":
			if !envKey.MatchString(content) {
				t.Errorf("%s: must set ENV", name)
			}
		}
	}
}

func composeValue(block, key string) (string, bool) {
	m := regexp.MustCompile(`(?m)^\s*` + key + `:\s*"?([^"\n]*)"?$`).FindStringSubmatch(block)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

func gitopsValue(content, key string) (string, bool) {
	m := regexp.MustCompile(`(?m)^\s*` + key + `:\s*["']?([^"'#\n]*?)["']?\s*(#.*)?$`).FindStringSubmatch(content)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func TestDeployFilesCarryKafkaSettings(t *testing.T) {
	// scenario: The deploy files carry the Kafka and referral settings
	repo := filepath.Join(serviceRoot(t), "..", "..", "..")
	composeFile := readFile(t, filepath.Join(repo, "infra/compose/services.yaml"))
	block := composeBlock(t, composeFile, "referral")
	baseline := readFile(t, filepath.Join(repo, "infra/gitops", "services", "referral.yaml"))

	if !regexp.MustCompile(`(?m)^\s+redpanda-init:\s*$`).MatchString(block) {
		t.Error("compose referral does not list redpanda-init in depends_on")
	}

	fields := strings.Fields(readFile(t, filepath.Join(repo, "infra", "compose", "topics.txt")))
	has := func(topic string) bool {
		for _, f := range fields {
			if f == topic {
				return true
			}
		}
		return false
	}

	t.Setenv("ENV", "local")
	t.Setenv("GRPC_PORT", "50062")
	t.Setenv("DATABASE_URL", testDSN)
	t.Setenv("UPSTREAM_AUDIT_ADDR", "audit:50066")
	cleanEnvKeepRequired(t)
	s, err := config.Load()
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	for _, topic := range []string{s.Referral.EventsTopic, s.Referral.IdentityDLQTopic, s.Referral.OrderDLQTopic} {
		if !has(topic) {
			t.Errorf("topics.txt does not list %s", topic)
		}
	}
	for _, topic := range []string{"referral.events", "identity.events.referral-signup.dlq", "order.events.referral.dlq"} {
		if !has(topic) {
			t.Errorf("topics.txt does not list %s", topic)
		}
	}
	for key, want := range map[string]string{
		"REFERRAL_EVENTS_TOPIC":       s.Referral.EventsTopic,
		"REFERRAL_IDENTITY_DLQ_TOPIC": s.Referral.IdentityDLQTopic,
		"REFERRAL_ORDER_DLQ_TOPIC":    s.Referral.OrderDLQTopic,
		"IDENTITY_EVENTS_TOPIC":       s.Referral.IdentityTopic,
		"ORDER_EVENTS_TOPIC":          s.Referral.OrderTopic,
	} {
		if got, ok := composeValue(block, key); ok && got != want {
			t.Errorf("compose %s = %q, config default is %q", key, got, want)
		}
		if got, ok := gitopsValue(baseline, key); ok && got != want {
			t.Errorf("gitops %s = %q, config default is %q", key, got, want)
		}
	}
	for _, f := range regexp.MustCompile(`[A-Z][A-Z0-9_]*_ENABLED`).FindAllString(block+baseline, -1) {
		if f != "OTEL_ENABLED" && f != "GRPC_REFLECTION_ENABLED" {
			t.Errorf("deploy files contain removed flag %s", f)
		}
	}
}

func cleanEnvKeepRequired(t *testing.T) {
	t.Helper()
	for _, k := range managedKeys {
		switch k {
		case "ENV", "GRPC_PORT", "DATABASE_URL", "UPSTREAM_AUDIT_ADDR":
			continue
		}
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
}
