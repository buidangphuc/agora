package duckdb

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

const benchBatch = 500

func benchWriter(b *testing.B, table string, rows int) *Writer {
	b.Helper()
	w, err := Open(context.Background(), filepath.Join(b.TempDir(), "bench.duckdb"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = w.Close() })
	fillTable(b, w, table, rows)
	return w
}

func benchSizes(b *testing.B, table string, write func(b *testing.B, w *Writer, round int)) {
	for _, rows := range []int{0, 100_000, 1_000_000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			w := benchWriter(b, table, rows)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				write(b, w, i)
			}
		})
	}
}

func BenchmarkWrite(b *testing.B) {
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	benchSizes(b, warehouse.TableName, func(b *testing.B, w *Writer, round int) {
		batch := make([]*warehouse.TrackingRecord, benchBatch)
		for i := range batch {
			batch[i] = &warehouse.TrackingRecord{
				EventID: hashID(fmt.Sprint("bench-", round), i), EventType: "view", ListingID: "l1", OccurredAt: at,
			}
		}
		if err := w.Write(context.Background(), batch); err != nil {
			b.Fatal(err)
		}
	})
}

func BenchmarkWriteOrderFacts(b *testing.B) {
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	benchSizes(b, warehouse.OrderFactsTableName, func(b *testing.B, w *Writer, round int) {
		batch := make([]*warehouse.OrderFactRecord, benchBatch)
		for i := range batch {
			batch[i] = &warehouse.OrderFactRecord{
				EventID: hashID(fmt.Sprint("bench-", round), i), OrderID: "o1", ListingID: "l1", SellerID: "s1",
				Quantity: 1, UnitPrice: 10, Currency: "VND", OccurredAt: at, RecordedAt: at, Status: "PAID",
			}
		}
		if err := w.WriteOrderFacts(context.Background(), batch); err != nil {
			b.Fatal(err)
		}
	})
}
