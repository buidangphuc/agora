package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestNoSQLOfTheListingServiceTypesACodeValue(t *testing.T) {
	sqlguard.Check(t, "..")
}
