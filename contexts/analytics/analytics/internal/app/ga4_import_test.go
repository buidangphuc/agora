package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4import"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

func writeGA4Day(t *testing.T, dir string, day time.Time) {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(fmt.Sprintf(`COPY (SELECT '%[1]s' AS event_date, CAST(%[2]d AS BIGINT) AS event_timestamp,
	 'view_item' AS event_name, 'visitor' AS user_pseudo_id,
	 [ {'key':'ga_session_id','value':{'string_value':CAST(NULL AS VARCHAR),'int_value':CAST(1 AS BIGINT)}} ] AS event_params,
	 {'name':'c','medium':'cpc','source':'google'} AS traffic_source) TO '%[3]s' (FORMAT PARQUET)`,
		day.Format("20060102"), day.Add(10*time.Hour).UnixMicro(), filepath.Join(dir, "events_"+day.Format("20060102")+".parquet")))
	require.NoError(t, err)
}

func captureWarehouse(t *testing.T) func() *duckdb.Writer {
	t.Helper()
	opened := make(chan *duckdb.Writer, 1)
	app.SetHooks(t, app.Hooks{OpenWarehouse: func(ctx context.Context, s config.Settings) (*duckdb.Writer, error) {
		w, err := duckdb.Open(ctx, s.Warehouse.DuckDBPath, duckdb.WithTombstoneSecret(s.Erasure.TombstoneSecret))
		if err == nil {
			opened <- w
		}
		return w, err
	}})
	return func() *duckdb.Writer {
		select {
		case w := <-opened:
			return w
		case <-time.After(20 * time.Second):
			t.Fatal("the consumer did not open the warehouse")
			return nil
		}
	}
}

func rowsOfDay(t *testing.T, w *duckdb.Writer, table string, day time.Time) int {
	t.Helper()
	var n int
	require.NoError(t, w.DB().QueryRowContext(context.Background(),
		fmt.Sprintf("SELECT count(*) FROM %s WHERE export_date = CAST(? AS DATE)", table), day.Format("2006-01-02")).Scan(&n))
	return n
}

func TestImportTriggerIsNotServedOnTheMetricsAddress(t *testing.T) {
	metrics := net.JoinHostPort("127.0.0.1", strconv.Itoa(testkit.FreePort(t)))
	s := baseSettings(t, closedBroker(t), map[string]string{"METRICS_ADDR": metrics})
	waitUp(t, startProc(t, app.RunConsumer, s))
	testkit.Eventually(t, 10*time.Second, func() bool { return dialErr(metrics) == nil })

	resp, err := http.Post("http://"+metrics+"/internal/ga4import?date=2024-03-05", "", nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, err = http.Get("http://" + metrics + "/metrics")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestCLIImportsThroughTheLoopbackListenerWithoutAMetricsAddress(t *testing.T) {
	day := time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC)
	fixtures := t.TempDir()
	writeGA4Day(t, fixtures, day)
	warehouse := captureWarehouse(t)
	s := baseSettings(t, closedBroker(t), map[string]string{
		"METRICS_ADDR": "", "MOCK_DATA": "ga4export", "GA4_EXPORT_FIXTURE_DIR": fixtures,
	})
	waitUp(t, startProc(t, app.RunConsumer, s))
	w := warehouse()
	testkit.Eventually(t, 10*time.Second, func() bool { return dialErr(os.Getenv("GA4_IMPORT_TRIGGER_ADDR")) == nil })

	var out, errb bytes.Buffer
	code := ga4import.RunCLI(context.Background(), []string{"--date", "2024-03-05"}, &out, &errb)
	require.Zero(t, code, errb.String())
	assert.Equal(t, 1, rowsOfDay(t, w, "ga4_sessions", day))
	assert.Equal(t, 1, rowsOfDay(t, w, "ga4_import_runs", day))
}

func TestARestartImportsTheDaysOfTheDowntime(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	missed := []time.Time{today.AddDate(0, 0, -3), today.AddDate(0, 0, -2)}
	fixtures := t.TempDir()
	for _, d := range missed {
		writeGA4Day(t, fixtures, d)
	}
	warehouse := captureWarehouse(t)
	s := baseSettings(t, closedBroker(t), map[string]string{
		"MOCK_DATA": "ga4export", "GA4_EXPORT_FIXTURE_DIR": fixtures,
	})
	waitUp(t, startProc(t, app.RunConsumer, s))
	w := warehouse()

	testkit.Eventually(t, 20*time.Second, func() bool {
		return rowsOfDay(t, w, "ga4_import_runs", missed[0]) == 1 && rowsOfDay(t, w, "ga4_import_runs", missed[1]) == 1
	})
	for _, d := range missed {
		assert.Equal(t, 1, rowsOfDay(t, w, "ga4_sessions", d))
	}
}
