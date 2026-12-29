package app_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
)

func TestOnlyResendIsACommand(t *testing.T) {
	s := domainSettings(1, "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "")
	for _, args := range [][]string{{"resnd"}, {"resend", "now"}} {
		var out bytes.Buffer
		if err := app.Command(context.Background(), s, args, &out); !errors.Is(err, app.ErrUnknownCommand) {
			t.Errorf("%v: err = %v, want the usage error", args, err)
		}
	}
}
