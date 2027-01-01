package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestNoSQLOfTheServiceTypesACodeValue(t *testing.T) {
	sqlguard.Check(t, "..")
}
