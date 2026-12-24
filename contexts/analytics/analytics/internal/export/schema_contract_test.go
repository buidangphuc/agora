package export_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

func parquetSchema(t *testing.T, w *duckdb.Writer, path string) map[string]string {
	t.Helper()
	rows, err := w.DB().QueryContext(context.Background(),
		"SELECT column_name, column_type FROM (DESCRIBE SELECT * FROM read_parquet('"+path+"'))")
	if err != nil {
		t.Fatalf("describe %s: %v", path, err)
	}
	defer rows.Close()
	columns := map[string]string{}
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			t.Fatalf("scan: %v", err)
		}
		columns[name] = kind
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return columns
}

func TestExportSchemasMatchTheGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/export_schemas.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var golden map[string]map[string]string
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden: %v", err)
	}

	w := openWriter(t)
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Cycle(context.Background(), w, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Cycle: %v", err)
	}
	got := map[string]map[string]string{}
	for _, target := range export.Targets(path) {
		got[filepath.Base(target.Path)] = parquetSchema(t, w, target.Path)
	}
	if !reflect.DeepEqual(got, golden) {
		actual, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("exported schemas differ from testdata/export_schemas.json; exported:\n%s", actual)
	}
}
