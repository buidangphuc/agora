package testkit

import (
	"errors"
	"testing"
)

func TestOnlyATakenHostPortIsTriedAgain(t *testing.T) {
	for text, want := range map[string]bool{
		"driver failed programming external connectivity: failed to bind host port 0.0.0.0:49858/tcp: address already in use": true,
		"Bind for 0.0.0.0:49858 failed: port is already allocated":                                                            true,
		"No such image: redpanda":                     false,
		"wait until ready: context deadline exceeded": false,
	} {
		if got := hostPortTaken(errors.New(text)); got != want {
			t.Errorf("hostPortTaken(%q) = %v, want %v", text, got, want)
		}
	}
}
