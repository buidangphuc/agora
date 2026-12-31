package store_test

import (
	"context"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestOnlyFailedMoneyWithoutAnUndoIsCounted(t *testing.T) {
	pool := migratedPool(t)
	ledger := creditedOrder(t, pool, 1000)
	if _, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO unmatched_money (id, provider, provider_txn_id, amount, reason) VALUES ('u', 'mock', 'txn', 5, $1)`,
		"WRONG_AMOUNT")
	mustExec(t, pool, `INSERT INTO provider_refunds (id, provider, provider_txn_id, unmatched_id, amount, status, next_try_at)
		VALUES ('unmatched:u', 'mock', 'txn', 'u', 5, $1, now())`, "FAILED")
	mustExec(t, pool, `UPDATE provider_refunds SET status = $1 WHERE id = 'return:r1'`, "FAILED")

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	registration, err := store.RegisterRefundMetrics(provider.Meter("payment/refunds"), pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	got := int64(-1)
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if data, ok := m.Data.(metricdata.Gauge[int64]); ok && m.Name == "payment.unmatched_refunds_failed" {
				got = data.DataPoints[0].Value
			}
		}
	}
	if got != 1 {
		t.Fatalf("gauge %d, want 1", got)
	}
}
