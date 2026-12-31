package warehouse_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestSQLTakesEveryCodeValueFromAConstant(t *testing.T) {
	sqlguard.Check(t, "..")
}
