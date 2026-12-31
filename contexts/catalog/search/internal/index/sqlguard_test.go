package index_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestNoQueryOfTheSearchServiceTypesACodeValue(t *testing.T) {
	sqlguard.Check(t, "..")
}
