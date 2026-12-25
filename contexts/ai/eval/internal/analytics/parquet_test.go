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

const (
	null       = "<null>"
	inAnswer   = "assistant.suggestions"
	exportFile = "tracking_events.parquet"
)

func exportDir(t *testing.T, impressionType arrow.DataType, rowGroups ...[][4]string) string {
	t.Helper()
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "event_type", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "principal_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "placement_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "impression_id", Type: impressionType, Nullable: true},
	}, nil)
	dir := t.TempDir()
	writeColumns(t, filepath.Join(dir, exportFile), schema, rowGroups...)
	return dir
}

func writeColumns(t *testing.T, path string, schema *arrow.Schema, rowGroups ...[][4]string) {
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
		rowGroups      [][][4]string
		want           []analytics.Event
	}{
		"a null impression id": {
			arrow.BinaryTypes.String,
			[][][4]string{{{"impression", "u1", inAnswer, null}, {"click", "u2", inAnswer, "r2"}}},
			[]analytics.Event{ev("impression", "u1", ""), ev("card_click", "u2", "r2")},
		},
		"a null principal in the middle": {
			arrow.BinaryTypes.String,
			[][][4]string{{{"impression", "u1", inAnswer, "r1"}, {"impression", null, inAnswer, "r2"}, {"click", "u3", inAnswer, "r3"}}},
			[]analytics.Event{ev("impression", "u1", "r1"), ev("impression", "", "r2"), ev("card_click", "u3", "r3")},
		},
		"two row groups": {
			arrow.BinaryTypes.String,
			[][][4]string{
				{{"impression", "u1", inAnswer, "r1"}, {null, "u2", inAnswer, "r2"}},
				{{"click", null, inAnswer, "r3"}, {"add_to_cart", "u4", null, "r4"}},
			},
			[]analytics.Event{ev("impression", "u1", "r1"), ev("card_click", "", "r3"), ev("add_to_cart", "u4", "r4")},
		},
		"a column that is no text": {
			arrow.PrimitiveTypes.Int64,
			[][][4]string{{{"impression", "u1", inAnswer, "1"}, {"click", "u2", inAnswer, "2"}}},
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

func TestOnlyCardsOfAnAnswerCount(t *testing.T) {
	dir := exportDir(t, arrow.BinaryTypes.String, [][4]string{
		{"impression", "u1", inAnswer, "r1"},
		{"impression", "u1", "search.results", "r1"},
		{"click", "u1", "search.results", "r1"},
		{"click", "u1", null, "r1"},
		{"view", "u1", inAnswer, "r1"},
		{"ai_interaction", "u1", null, "r1"},
	})
	got, err := analytics.ParquetDir(dir).Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []analytics.Event{ev("impression", "u1", "r1")}; !slices.Equal(got, want) {
		t.Errorf("events = %+v, want %+v", got, want)
	}
}

func TestAnExportWithoutClicksStillReads(t *testing.T) {
	got, err := analytics.ParquetDir(exportDir(t, arrow.BinaryTypes.String, [][4]string{
		{"impression", "u1", inAnswer, "r1"}, {"view", "u1", null, null},
	})).Events(t.Context())
	if want := []analytics.Event{ev("impression", "u1", "r1")}; err != nil || !slices.Equal(got, want) {
		t.Errorf("events = %+v, err = %v, want %+v", got, err, want)
	}
}

func textColumns(names ...string) *arrow.Schema {
	var fields []arrow.Field
	for _, n := range names {
		fields = append(fields, arrow.Field{Name: n, Type: arrow.BinaryTypes.String, Nullable: true})
	}
	return arrow.NewSchema(fields, nil)
}

func TestOnlyTheTrackingFileOfTheFolderIsRead(t *testing.T) {
	dir := t.TempDir()
	if got, err := analytics.ParquetDir(dir).Events(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("empty folder: events = %+v, err = %v", got, err)
	}
	columns := textColumns("event_type", "principal_id", "placement_id", "impression_id")
	row := [][4]string{{"impression", "u1", inAnswer, "r1"}}
	writeColumns(t, filepath.Join(dir, exportFile), columns, row)
	writeColumns(t, filepath.Join(dir, "tracking_events_resolved.parquet"), columns, row)
	writeColumns(t, filepath.Join(dir, "order_facts.parquet"), textColumns("order_id"), [][4]string{{"o1"}})
	if err := os.WriteFile(filepath.Join(dir, exportFile+".tmp"), []byte("half written"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := analytics.ParquetDir(dir).Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []analytics.Event{ev("impression", "u1", "r1")}; !slices.Equal(got, want) {
		t.Errorf("events = %+v, want %+v", got, want)
	}
}

func TestABadExportFileIsNamedAndNoEventsAreReturned(t *testing.T) {
	for name, tc := range map[string]struct {
		bad  func(t *testing.T, path string)
		want string
	}{
		"a missing column": {func(t *testing.T, path string) {
			writeColumns(t, path, textColumns("event_type", "principal_id", "placement_id"), [][4]string{{"impression", "u2", inAnswer}})
		}, "missing column impression_id"},
		"a corrupt file": {func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("half written"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			tc.bad(t, filepath.Join(dir, exportFile))
			got, err := analytics.ParquetDir(dir).Events(t.Context())
			if err == nil || !strings.HasPrefix(err.Error(), exportFile+": ") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %s named with %q", err, exportFile, tc.want)
			}
			if got != nil {
				t.Errorf("events beside the error: %+v", got)
			}
		})
	}
}
