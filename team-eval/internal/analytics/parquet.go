package analytics

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"
)

type ParquetDir string

func (d ParquetDir) Events(ctx context.Context) ([]Event, error) {
	entries, err := os.ReadDir(string(d))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".parquet" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []Event
	for _, n := range names {
		evs, err := readFile(ctx, filepath.Join(string(d), n))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, evs...)
	}
	return out, nil
}

func readFile(ctx context.Context, path string) ([]Event, error) {
	rdr, err := file.OpenParquetFile(path, false)
	if err != nil {
		return nil, err
	}
	defer rdr.Close()
	fr, err := pqarrow.NewFileReader(rdr, pqarrow.ArrowReadProperties{}, memory.DefaultAllocator)
	if err != nil {
		return nil, err
	}
	tbl, err := fr.ReadTable(ctx)
	if err != nil {
		return nil, err
	}
	defer tbl.Release()
	cols := map[string]*arrow.Chunked{}
	for i, f := range tbl.Schema().Fields() {
		cols[f.Name] = tbl.Column(i).Data()
	}
	for _, n := range []string{"action", "principal_id", "impression_id"} {
		if cols[n] == nil {
			return nil, fmt.Errorf("missing column %s", n)
		}
	}
	rows := int(tbl.NumRows())
	action, principal, impression := flatten(cols["action"], rows), flatten(cols["principal_id"], rows), flatten(cols["impression_id"], rows)
	out := make([]Event, 0, rows)
	for i := range rows {
		out = append(out, Event{Action: action[i], PrincipalID: principal[i], ImpressionID: impression[i]})
	}
	return out, nil
}

func flatten(c *arrow.Chunked, rows int) []string {
	out := make([]string, 0, rows)
	for _, ch := range c.Chunks() {
		s, ok := ch.(*array.String)
		for i := range ch.Len() {
			if ok && s.IsValid(i) {
				out = append(out, s.Value(i))
			} else {
				out = append(out, "")
			}
		}
	}
	return out
}
