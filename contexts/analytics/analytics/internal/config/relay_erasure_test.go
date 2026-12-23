package config_test

import (
	"os"
	"strings"
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
)

var relayErasureKeys = []string{"GA4_RELAY_ERASURE_CONSUMER_GROUP", "GA4_RELAY_ERASURE_DLQ_TOPIC"}

func enableRelay(t *testing.T) {
	t.Helper()
	localEnv(t)
	t.Setenv("GA4_API_SECRET", "ga4-secret")
	t.Setenv("GA4_MEASUREMENT_ID", "G-ABC123")
	t.Setenv("GA4_EXPORT_DATASET", "ga4_export")
}

// Scenario: AUE-47 An empty relay erasure setting refuses start
func TestLoadRejectsEmptyRelayErasureSettings(t *testing.T) {
	for _, key := range relayErasureKeys {
		t.Run(key, func(t *testing.T) {
			enableRelay(t)
			t.Setenv(key, "")
			_, err := config.Load()
			mustErrNaming(t, err, key)

			localEnv(t)
			t.Setenv(key, "")
			if _, err := config.Load(); err != nil {
				t.Fatalf("relay disabled, empty %s: %v", key, err)
			}
		})
	}
	enableRelay(t)
	t.Setenv("GA4_RELAY_ERASURE_CONSUMER_GROUP", "   ")
	_, err := config.Load()
	mustErrNaming(t, err, "GA4_RELAY_ERASURE_CONSUMER_GROUP")
}

// Scenario: AUE-47 The relay erasure keys are listed with their defaults
func TestEnvExampleListsRelayErasureKeys(t *testing.T) {
	b, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		lines[strings.TrimSpace(l)] = true
	}
	for _, want := range []string{
		"GA4_RELAY_ERASURE_CONSUMER_GROUP=team-analytics.ga4-relay-erasure",
		"GA4_RELAY_ERASURE_DLQ_TOPIC=identity.events.analytics-relay.dlq",
	} {
		if !lines[want] {
			t.Errorf("example settings file has no line %q", want)
		}
	}
	if err := sdkconfig.CheckEnvExample("../../.env.example", config.Settings{}); err != nil {
		t.Error(err)
	}
	enableRelay(t)
	s := mustLoad(t)
	if s.GA4.RelayErasureConsumerGroup != "team-analytics.ga4-relay-erasure" || s.GA4.RelayErasureDLQTopic != "identity.events.analytics-relay.dlq" {
		t.Errorf("defaults = %q, %q", s.GA4.RelayErasureConsumerGroup, s.GA4.RelayErasureDLQTopic)
	}
}
