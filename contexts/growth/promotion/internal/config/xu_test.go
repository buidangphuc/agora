package config_test

import (
	"strings"
	"testing"
)

func TestXuCheckInAmountMustBePositive(t *testing.T) {
	localEnv(t)
	s, err := loadSettings(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := asInt64(t, settingByEnvKey(t, s, "XU_CHECKIN_AMOUNT")); got != 200 {
		t.Errorf("default = %d, want 200", got)
	}
	for _, val := range []string{"0", "-1"} {
		t.Setenv("XU_CHECKIN_AMOUNT", val)
		if _, err := loadSettings(t); err == nil || !strings.Contains(err.Error(), "XU_CHECKIN_AMOUNT") {
			t.Errorf("XU_CHECKIN_AMOUNT=%s: %v, want a refusal that names the setting", val, err)
		}
	}
}
