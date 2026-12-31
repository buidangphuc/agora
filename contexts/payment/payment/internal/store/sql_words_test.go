package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestNoSQLOfThePaymentServiceTypesACode(t *testing.T) {
	found, err := sqlguard.Find("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("%s:%d types a code value into SQL: %s", f.File, f.Line, f.Text)
	}
}
