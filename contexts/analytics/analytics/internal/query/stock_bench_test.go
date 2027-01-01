package query_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func BenchmarkStockReport(b *testing.B) {
	const units, factsPerUnit, shops, calls, orderLines = 1000, 100, 5, 30, 20000
	ctx := context.Background()
	w, err := duckdb.Open(ctx, filepath.Join(b.TempDir(), "bench.duckdb"))
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	for _, q := range []string{
		fmt.Sprintf(`INSERT INTO %s (listing_id, seller_id, updated_at, status)
SELECT 'lst-' || u, 'seller-' || (u // %d), TIMESTAMP '2026-01-01', '%s' FROM range(%d) r(u)`,
			warehouse.ListingSellersTableName, units, listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, units*shops),
		fmt.Sprintf(`INSERT INTO %s (event_id, listing_id, variant_id, stock, full_listing, occurred_at, ingested_at)
SELECT 'e-' || u || '-' || f || '/', 'lst-' || u, '', CASE WHEN (f + u) %% 3 = 0 THEN 0 ELSE f %% 7 END, f %% 10 = 0,
  TIMESTAMP '2026-12-31 12:00:00' - to_hours((%d - f) * 10), TIMESTAMP '2026-12-31'
FROM range(%d) r(u), range(%d) s(f) ORDER BY f, u`,
			warehouse.StockFactsTableName, factsPerUnit, units*shops, factsPerUnit),
		fmt.Sprintf(`INSERT INTO %s (event_id, order_id, listing_id, variant_id, seller_id, quantity, unit_price, line_amount, currency, occurred_at, status)
SELECT 's-' || i, 'o-' || i, 'lst-' || (%d + i %% 900), '', 'seller-1', 1, 1000 + i %% 97, 1000 + i %% 97, 'VND',
  TIMESTAMP '2026-12-31 12:00:00' - to_minutes(i * 2), '%s' FROM range(%d) r(i)`,
			warehouse.OrderFactsTableName, units, warehouse.OrderFactPaid, orderLines),
	} {
		if _, err := w.DB().ExecContext(ctx, q); err != nil {
			b.Fatal(err)
		}
	}
	repo := query.NewDuckDBRepository(w.DB())
	urgent := make([]time.Duration, 0, calls)
	unsold := make([]time.Duration, 0, calls)
	for b.Loop() {
		for range calls {
			start := time.Now()
			r, err := repo.StockReport(ctx, "seller-1", stockNow, query.StockViewUrgent, 100)
			if err != nil || r.Units != units || len(r.Rows) != 100 || r.Unsold == 0 {
				b.Fatalf("units = %d, rows = %d, unsold = %d, err = %v", r.Units, len(r.Rows), r.Unsold, err)
			}
			urgent = append(urgent, time.Since(start))
			start = time.Now()
			r, err = repo.StockReport(ctx, "seller-1", stockNow, query.StockViewUnsold, 20)
			if err != nil || r.Units != units || len(r.Rows) != 20 {
				b.Fatalf("unsold view: units = %d, rows = %d, err = %v", r.Units, len(r.Rows), err)
			}
			unsold = append(unsold, time.Since(start))
		}
	}
	for name, took := range map[string][]time.Duration{"p95-urgent-ms": urgent, "p95-unsold-ms": unsold} {
		slices.Sort(took)
		b.ReportMetric(float64(took[len(took)*95/100].Milliseconds()), name)
	}
}
