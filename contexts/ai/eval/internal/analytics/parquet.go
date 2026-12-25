package analytics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"
)

type ParquetDir string

const (
	exportFile         = "tracking_events.parquet"
	assistantPlacement = "assistant.suggestions"
)

var exportColumns = []string{"event_type", "principal_id", "placement_id", "impression_id"}

func (d ParquetDir) Events(ctx context.Context) ([]Event, error) {
	if _, err := os.Stat(string(d)); err != nil {
		return nil, err
	}
	out, err := readFile(ctx, filepath.Join(string(d), exportFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", exportFile, err)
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
	indices := make([]int, len(exportColumns))
	for i, n := range exportColumns {
		if indices[i] = rdr.MetaData().Schema.ColumnIndexByName(n); indices[i] < 0 {
			return nil, fmt.Errorf("missing column %s", n)
		}
	}
	groups := make([]int, rdr.NumRowGroups())
	for i := range groups {
		groups[i] = i
	}
	tbl, err := fr.ReadRowGroups(ctx, indices, groups)
	if err != nil {
		return nil, err
	}
	defer tbl.Release()
	rows := int(tbl.NumRows())
	cells := map[string][]string{}
	for i, f := range tbl.Schema().Fields() {
		cells[f.Name] = flatten(tbl.Column(i).Data(), rows)
	}
	var out []Event
	for i := range rows {
		if action := actionOf(cells["event_type"][i], cells["placement_id"][i]); action != "" {
			out = append(out, Event{Action: action, PrincipalID: cells["principal_id"][i], ImpressionID: cells["impression_id"][i]})
		}
	}
	return out, nil
}

func actionOf(eventType, placement string) string {
	switch {
	case eventType == "impression" && placement == assistantPlacement:
		return "impression"
	case eventType == "click" && placement == assistantPlacement:
		return "card_click"
	case eventType == "add_to_cart":
		return "add_to_cart"
	default:
		return ""
	}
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
