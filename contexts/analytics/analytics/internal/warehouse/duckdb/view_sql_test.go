package duckdb

import (
	"os"
	"strings"
	"testing"
)

func TestTheSQLOfEveryViewIsUnchanged(t *testing.T) {
	var got strings.Builder
	for _, step := range schemaSteps() {
		if strings.HasPrefix(step.ddl, "CREATE OR REPLACE VIEW") {
			got.WriteString(step.ddl + ";\n")
		}
	}
	want, err := os.ReadFile("testdata/views.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("view SQL changed:\n%s", got.String())
	}
}
