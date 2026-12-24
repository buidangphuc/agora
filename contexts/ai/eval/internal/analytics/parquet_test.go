package analytics_test

import (
	"os"
	"path/filepath"
	"slices"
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
	f, err := os.Create(filepath.Join(dir, "events.parquet"))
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
			for i, cell := range row {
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
	return dir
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
