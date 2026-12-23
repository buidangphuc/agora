package config_test

import (
	"testing"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

	"github.com/buidangphuc/agora/packages/go/examples/hello/internal/config"
)

func TestEnvExampleInSync(t *testing.T) {
	if err := sdkconfig.CheckEnvExample("../../.env.example", config.Settings{}); err != nil {
		t.Fatal(err)
	}
}
