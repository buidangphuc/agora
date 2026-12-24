package analytics_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
)

const null = "<null>"

func exportDir(t *testing.T, impressionType arrow.DataType, rowGroups ...[][3]string) string {
	t.Helper()
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "action", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "principal_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "impression_id", Type: impressionType, Nullable: true},
	}, nil)
	dir := t.TempDir()
	writeColumns(t, filepath.Join(dir, "events.parquet"), schema, rowGroups...)
	return dir
}

func writeColumns(t *testing.T, path string, schema *arrow.Schema, rowGroups ...[][3]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := pqarrow.NewFileWriter(schema, f, nil, pqarrow.DefaultWriterProps())
	if err != nil {
		t.Fatal(err)
	}
	for _, rows := range rowGroups {
		b := array.NewRecordBuilder(memory.DefaultAllocator, schema)
		for _, row := range rows {
			for i, cell := range row[:schema.NumFields()] {
				if cell == null {
					b.Field(i).AppendNull()
				} else if err := b.Field(i).AppendValueFromString(cell); err != nil {
					t.Fatal(err)
				}
			}
		}
		rec := b.NewRecord()
		err := w.Write(rec)
		rec.Release()
		b.Release()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestANullCellKeepsItsRowTogether(t *testing.T) {
	for name, tc := range map[string]struct {
		impressionType arrow.DataType
		rowGroups      [][][3]string
		want           []analytics.Event
	}{
		"a null impression id": {
			arrow.BinaryTypes.String,
			[][][3]string{{{"impression", "u1", null}, {"card_click", "u2", "r2"}}},
			[]analytics.Event{ev("impression", "u1", ""), ev("card_click", "u2", "r2")},
		},
		"a null principal in the middle": {
			arrow.BinaryTypes.String,
			[][][3]string{{{"impression", "u1", "r1"}, {"impression", null, "r2"}, {"card_click", "u3", "r3"}}},
			[]analytics.Event{ev("impression", "u1", "r1"), ev("impression", "", "r2"), ev("card_click", "u3", "r3")},
		},
		"two row groups": {
			arrow.BinaryTypes.String,
			[][][3]string{
				{{"impression", "u1", "r1"}, {null, "u2", "r2"}},
				{{"card_click", null, "r3"}, {"add_to_cart", "u4", "r4"}},
			},
			[]analytics.Event{ev("impression", "u1", "r1"), ev("", "u2", "r2"), ev("card_click", "", "r3"), ev("add_to_cart", "u4", "r4")},
		},
		"a column that is no text": {
			arrow.PrimitiveTypes.Int64,
			[][][3]string{{{"impression", "u1", "1"}, {"card_click", "u2", "2"}}},
			[]analytics.Event{ev("impression", "u1", ""), ev("card_click", "u2", "")},
		},
		"no rows": {arrow.BinaryTypes.String, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := analytics.ParquetDir(exportDir(t, tc.impressionType, tc.rowGroups...)).Events(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("events = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func textColumns(names ...string) *arrow.Schema {
	var fields []arrow.Field
	for _, n := range names {
		fields = append(fields, arrow.Field{Name: n, Type: arrow.BinaryTypes.String, Nullable: true})
	}
	return arrow.NewSchema(fields, nil)
}

func TestOnlyTheParquetFilesOfTheFolderAreReadInNameOrder(t *testing.T) {
	dir := t.TempDir()
	if got, err := analytics.ParquetDir(dir).Events(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("empty folder: events = %+v, err = %v", got, err)
	}
	columns := textColumns("action", "principal_id", "impression_id")
	writeColumns(t, filepath.Join(dir, "b.parquet"), columns, [][3]string{{"impression", "u2", "r2"}})
	writeColumns(t, filepath.Join(dir, "a.parquet"), columns, [][3]string{{"impression", "u1", "r1"}})
	for _, name := range []string{"notes.txt", "a.parquet.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("half written"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := filepath.Join(dir, "old.parquet")
	if err := os.Mkdir(old, 0o700); err != nil {
		t.Fatal(err)
	}
	writeColumns(t, filepath.Join(old, "c.parquet"), columns, [][3]string{{"impression", "u3", "r3"}})

	got, err := analytics.ParquetDir(dir).Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []analytics.Event{ev("impression", "u1", "r1"), ev("impression", "u2", "r2")}; !slices.Equal(got, want) {
		t.Errorf("events = %+v, want %+v", got, want)
	}
}

func TestABadExportFileIsNamedAndNoEventsAreReturned(t *testing.T) {
	for name, tc := range map[string]struct {
		bad  func(t *testing.T, path string)
		want string
	}{
		"a missing column": {func(t *testing.T, path string) {
			writeColumns(t, path, textColumns("action", "principal_id"), [][3]string{{"impression", "u2"}})
		}, "missing column impression_id"},
		"a corrupt file": {func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("half written"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeColumns(t, filepath.Join(dir, "a.parquet"), textColumns("action", "principal_id", "impression_id"),
				[][3]string{{"impression", "u1", "r1"}})
			tc.bad(t, filepath.Join(dir, "b.parquet"))
			got, err := analytics.ParquetDir(dir).Events(t.Context())
			if err == nil || !strings.HasPrefix(err.Error(), "b.parquet: ") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want b.parquet named with %q", err, tc.want)
			}
			if got != nil {
				t.Errorf("events beside the error: %+v", got)
			}
		})
	}
}
