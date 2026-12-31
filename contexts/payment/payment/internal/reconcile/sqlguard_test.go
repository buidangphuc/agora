package reconcile_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func TestTheComparisonTypesNoCodeIntoSQL(t *testing.T) {
	sqlguard.Check(t, ".")
	found, err := sqlguard.Find("../store")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if f.File == "reconcile.go" {
			t.Errorf("store/%s:%d types a code value into SQL: %s", f.File, f.Line, f.Text)
		}
	}
}
