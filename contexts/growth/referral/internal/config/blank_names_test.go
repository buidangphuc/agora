package config_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
)

func TestBlankTopicGroupOrDLQNameIsRefused(t *testing.T) {
	for _, key := range []string{
		"IDENTITY_EVENTS_TOPIC", "ORDER_EVENTS_TOPIC", "REFERRAL_EVENTS_TOPIC",
		"REFERRAL_IDENTITY_CONSUMER_GROUP", "REFERRAL_ORDER_CONSUMER_GROUP", "REFERRAL_ERASURE_CONSUMER_GROUP",
		"REFERRAL_IDENTITY_DLQ_TOPIC", "REFERRAL_ORDER_DLQ_TOPIC", "REFERRAL_ERASURE_DLQ_TOPIC",
	} {
		t.Run(key, func(t *testing.T) {
			baseEnv(t, "local")
			t.Setenv(key, " ")
			if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("err = %v, want an error naming %s", err, key)
			}
		})
	}
}

func TestAllInvalidReferralSettingsAreReportedTogether(t *testing.T) {
	baseEnv(t, "local")
	t.Setenv("REFERRAL_DAILY_CAP", "0")
	t.Setenv("REFERRAL_ORDER_DLQ_TOPIC", " ")
	_, err := config.Load()
	for _, key := range []string{"REFERRAL_DAILY_CAP", "REFERRAL_ORDER_DLQ_TOPIC"} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("err = %v, want an error naming %s", err, key)
		}
	}
}
