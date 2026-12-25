package ga4import

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

const (
	TriggerPath = "/internal/ga4import"

	dateLayout      = "2006-01-02"
	catchUpDays     = 7
	catchUpDayLimit = 8 * time.Minute
)

type Importer struct {
	cfg      config.GA4
	mocks    *mockdata.Set
	w        *duckdb.Writer
	now      func() time.Time
	open     func(ctx context.Context) (Source, func() error, error)
	dayLimit time.Duration
	mu       sync.Mutex
}

func NewImporter(cfg config.GA4, mocks *mockdata.Set, w *duckdb.Writer) *Importer {
	g := &Importer{cfg: cfg, mocks: mocks, w: w, now: time.Now, dayLimit: catchUpDayLimit}
	g.open = g.openSource
	return g
}

func (g *Importer) openSource(ctx context.Context) (Source, func() error, error) {
	if g.mocks.Active("ga4export") {
		return NewFixtureSource(strings.TrimSpace(g.cfg.FixtureDir)), func() error { return nil }, nil
	}
	bq, err := NewBigQuerySource(ctx, g.cfg.BigQueryProject, strings.TrimSpace(g.cfg.ExportDataset))
	if err != nil {
		return nil, nil, fmt.Errorf("bigquery source: %w", err)
	}
	return bq, bq.Close, nil
}

func (g *Importer) configured() bool {
	return g.mocks.Active("ga4export") || strings.TrimSpace(g.cfg.ExportDataset) != ""
}

func (g *Importer) ImportDay(ctx context.Context, day time.Time) (int64, error) {
	if g.mocks.Active("ga4export") && strings.TrimSpace(g.cfg.FixtureDir) == "" {
		return 0, fmt.Errorf("ga4 export %s: GA4_EXPORT_FIXTURE_DIR is required when mock data enables ga4export", day.Format(dateLayout))
	}
	if !g.configured() {
		return 0, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	src, closeSource, err := g.open(ctx)
	if err != nil {
		return 0, fmt.Errorf("ga4 export %s: %w", day.Format(dateLayout), err)
	}
	defer func() { _ = closeSource() }()
	res, err := Run(ctx, g.w, src, day)
	if err != nil {
		return 0, err
	}
	return res.Rows, nil
}

func TriggerHandler(imp *Importer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		raw := r.URL.Query().Get("date")
		day, err := time.Parse(dateLayout, raw)
		if err != nil {
			http.Error(w, fmt.Sprintf("invalid date %q: want YYYY-MM-DD", raw), http.StatusBadRequest)
			return
		}
		if day.After(ImportDate(imp.now())) {
			http.Error(w, fmt.Sprintf("date %s is not over yet (UTC)", raw), http.StatusBadRequest)
			return
		}
		rows, err := imp.ImportDay(r.Context(), day)
		if err != nil {
			msg := err.Error()
			if !strings.Contains(msg, day.Format(dateLayout)) {
				msg = day.Format(dateLayout) + ": " + msg
			}
			http.Error(w, msg, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rows":` + strconv.FormatInt(rows, 10) + `}`))
	})
}

func ImportDate(now time.Time) time.Time {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
}

func (g *Importer) MissingDays(ctx context.Context, now time.Time) ([]time.Time, error) {
	at, err := time.Parse("15:04", g.cfg.ImportAt)
	if err != nil {
		return nil, fmt.Errorf("GA4_IMPORT_AT %q: want HH:MM: %w", g.cfg.ImportAt, err)
	}
	yesterday := ImportDate(now)
	first := yesterday.AddDate(0, 0, 1-catchUpDays)
	rows, err := g.w.DB().QueryContext(ctx,
		fmt.Sprintf("SELECT export_date FROM %s WHERE export_date BETWEEN ? AND ?", warehouse.GA4ImportRunsTableName), first, yesterday)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", warehouse.GA4ImportRunsTableName, err)
	}
	defer func() { _ = rows.Close() }()
	imported := map[string]bool{}
	for rows.Next() {
		var day time.Time
		if err := rows.Scan(&day); err != nil {
			return nil, fmt.Errorf("read %s: %w", warehouse.GA4ImportRunsTableName, err)
		}
		imported[day.Format(dateLayout)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", warehouse.GA4ImportRunsTableName, err)
	}

	last := yesterday
	n := now.UTC()
	if n.Hour()*60+n.Minute() < at.Hour()*60+at.Minute() {
		last = yesterday.AddDate(0, 0, -1)
	}
	var missing []time.Time
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		if !imported[day.Format(dateLayout)] {
			missing = append(missing, day)
		}
	}
	return missing, nil
}

func (g *Importer) importDayWithLimit(ctx context.Context, day time.Time) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, g.dayLimit)
	defer cancel()
	return g.ImportDay(ctx, day)
}

func (g *Importer) CatchUp(ctx context.Context, logger *slog.Logger) error {
	if !g.configured() {
		return nil
	}
	days, err := g.MissingDays(ctx, g.now())
	if err != nil {
		return fmt.Errorf("ga4 import catch-up: %w", err)
	}
	var missing []string
	var failures []error
	for _, day := range days {
		rows, err := g.importDayWithLimit(ctx, day)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			missing = append(missing, day.Format(dateLayout))
			failures = append(failures, err)
			continue
		}
		logger.InfoContext(ctx, "ga4 import done", "date", day.Format(dateLayout), "rows", rows)
	}
	if len(missing) > 0 {
		logger.WarnContext(ctx, "ga4 import days still missing", "dates", missing, "err", errors.Join(failures...))
	}
	return nil
}
