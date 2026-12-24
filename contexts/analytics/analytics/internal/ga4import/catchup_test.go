package ga4import_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4import"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

var catchUpToday = time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return catchUpToday.AddDate(0, 0, -n) }

func isoDays(days []time.Time) []string {
	out := []string{}
	for _, d := range days {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func addRuns(t *testing.T, w *duckdb.Writer, days ...time.Time) {
	t.Helper()
	for _, d := range days {
		if _, err := w.DB().Exec("INSERT INTO ga4_import_runs (export_date, rows, finished_at) VALUES (?,0,?)", d, d); err != nil {
			t.Fatal(err)
		}
	}
}

func runDays(t *testing.T, w *duckdb.Writer) []string {
	t.Helper()
	rows, err := w.DB().Query("SELECT CAST(export_date AS VARCHAR) FROM ga4_import_runs ORDER BY export_date")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func fixtureDay(t *testing.T, dir string, day time.Time) {
	t.Helper()
	writeFixture(t, dir, day, []ev{{"u1", "google", "cpc", "c1", "https://agora.test/p/1", 101, at(day, 10, 0)}})
}

func catchUpImporter(t *testing.T, cfg config.GA4, adapters string, w *duckdb.Writer, now time.Time) *ga4import.Importer {
	t.Helper()
	cfg.ImportAt = "03:30"
	imp := newImporter(t, cfg, adapters, w)
	imp.SetClock(func() time.Time { return now })
	return imp
}

func pass(t *testing.T, imp *ga4import.Importer) string {
	t.Helper()
	var logs bytes.Buffer
	if err := imp.CatchUp(context.Background(), slog.New(slog.NewTextHandler(&logs, nil))); err != nil {
		t.Fatal(err)
	}
	return logs.String()
}

func TestMissingDaysAreTheDaysWithoutARunOldestFirst(t *testing.T) {
	w := open(t)
	imp := catchUpImporter(t, config.GA4{}, "", w, at(catchUpToday, 12, 0))
	addRuns(t, w, daysAgo(8), daysAgo(7), daysAgo(6), daysAgo(4))
	for _, c := range []struct {
		name string
		now  time.Time
		want []time.Time
	}{
		{"after the import time", at(catchUpToday, 3, 30), []time.Time{daysAgo(5), daysAgo(3), daysAgo(2), daysAgo(1)}},
		{"before the import time", at(catchUpToday, 3, 29), []time.Time{daysAgo(5), daysAgo(3), daysAgo(2)}},
		{"in another time zone", at(catchUpToday, 3, 29).In(time.FixedZone("ICT", 7*3600)), []time.Time{daysAgo(5), daysAgo(3), daysAgo(2)}},
	} {
		got, err := imp.MissingDays(context.Background(), c.now)
		if err != nil || !slices.Equal(isoDays(got), isoDays(c.want)) {
			t.Errorf("%s: MissingDays = %v, %v, want %v", c.name, isoDays(got), err, isoDays(c.want))
		}
	}
	addRuns(t, w, daysAgo(5), daysAgo(3), daysAgo(2), daysAgo(1))
	if got, err := imp.MissingDays(context.Background(), at(catchUpToday, 12, 0)); err != nil || len(got) != 0 {
		t.Errorf("with a run for every day: MissingDays = %v, %v, want none", isoDays(got), err)
	}
}

func TestMissingDaysLooksBackSevenDays(t *testing.T) {
	imp := catchUpImporter(t, config.GA4{}, "", open(t), at(catchUpToday, 12, 0))
	got, err := imp.MissingDays(context.Background(), at(catchUpToday, 12, 0))
	if err != nil || len(got) != 7 || !got[0].Equal(daysAgo(7)) || !got[6].Equal(daysAgo(1)) {
		t.Errorf("MissingDays = %v, %v, want the 7 days before %v", isoDays(got), err, catchUpToday)
	}
}

func TestAFailedDayIsImportedByALaterPass(t *testing.T) {
	dir := t.TempDir()
	w := open(t)
	addRuns(t, w, daysAgo(7), daysAgo(6), daysAgo(5), daysAgo(4))
	fixtureDay(t, dir, daysAgo(2))
	fixtureDay(t, dir, daysAgo(1))
	imp := catchUpImporter(t, config.GA4{FixtureDir: dir}, "ga4export", w, at(catchUpToday, 12, 0))

	logs := pass(t, imp)
	want := isoDays([]time.Time{daysAgo(7), daysAgo(6), daysAgo(5), daysAgo(4), daysAgo(2), daysAgo(1)})
	if got := runDays(t, w); !slices.Equal(got, want) {
		t.Errorf("runs after the first pass = %v, want %v", got, want)
	}
	if n := strings.Count(logs, "level=WARN"); n != 1 || strings.Contains(logs, "level=ERROR") {
		t.Errorf("want one WARN and no ERROR for the pass, got\n%s", logs)
	}
	warn := logs[strings.Index(logs, "level=WARN"):]
	warn, _, _ = strings.Cut(warn, "\n")
	if missing := daysAgo(3).Format("2006-01-02"); !strings.Contains(warn, "["+missing+"]") {
		t.Errorf("the WARN must list only %s as missing, got %s", missing, warn)
	}

	fixtureDay(t, dir, daysAgo(3))
	logs = pass(t, imp)
	if n := len(sessions(t, w, daysAgo(3).Format("2006-01-02"))); n != 1 {
		t.Errorf("sessions of the failed day = %d, want 1", n)
	}
	if got := runDays(t, w); len(got) != 7 {
		t.Errorf("runs after the second pass = %v, want one for each of the 7 days", got)
	}
	if strings.Contains(logs, "level=WARN") {
		t.Errorf("want no WARN when nothing is missing, got\n%s", logs)
	}
	if logs = pass(t, imp); logs != "" {
		t.Errorf("a pass with nothing to do logs nothing, got\n%s", logs)
	}
}

type hangingDaySource struct {
	ga4import.Source
	day time.Time
}

func (s hangingDaySource) Extract(ctx context.Context, day time.Time) (*ga4import.Extract, error) {
	if day.Equal(s.day) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.Source.Extract(ctx, day)
}

func TestADayThatHangsDoesNotStopTheOtherDays(t *testing.T) {
	dir := t.TempDir()
	w := open(t)
	addRuns(t, w, daysAgo(7), daysAgo(6), daysAgo(5), daysAgo(4))
	fixtureDay(t, dir, daysAgo(2))
	fixtureDay(t, dir, daysAgo(1))
	imp := catchUpImporter(t, config.GA4{FixtureDir: dir}, "ga4export", w, at(catchUpToday, 12, 0))
	imp.SetSource(hangingDaySource{Source: ga4import.NewFixtureSource(dir), day: daysAgo(3)})
	imp.SetDayLimit(3 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var logs bytes.Buffer
	if err := imp.CatchUp(ctx, slog.New(slog.NewTextHandler(&logs, nil))); err != nil {
		t.Fatalf("the pass stopped at the hanging day: %v, runs = %v, logs = %q", err, runDays(t, w), logs.String())
	}
	want := isoDays([]time.Time{daysAgo(7), daysAgo(6), daysAgo(5), daysAgo(4), daysAgo(2), daysAgo(1)})
	if got := runDays(t, w); !slices.Equal(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
	if n := strings.Count(logs.String(), "level=WARN"); n != 1 || !strings.Contains(logs.String(), "dates=["+daysAgo(3).Format("2006-01-02")+"]") {
		t.Errorf("want one WARN that lists only the hanging day, got\n%s", logs.String())
	}
}

func TestAPassDoesNothingWhenUnconfigured_TheJobIsANoOpWhenUnconfigured(t *testing.T) {
	dir := t.TempDir()
	fixtureDay(t, dir, daysAgo(2))
	w := open(t)
	logs := pass(t, catchUpImporter(t, config.GA4{FixtureDir: dir}, "", w, at(catchUpToday, 12, 0)))
	if logs != "" {
		t.Errorf("want no log line, got\n%s", logs)
	}
	if got := runDays(t, w); len(got) != 0 {
		t.Errorf("runs = %v, want none", got)
	}
}

func TestAStoppedPassReportsNoMissingDays(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var logs bytes.Buffer
	imp := catchUpImporter(t, config.GA4{FixtureDir: t.TempDir()}, "ga4export", open(t), at(catchUpToday, 12, 0))
	if err := imp.CatchUp(ctx, slog.New(slog.NewTextHandler(&logs, nil))); err == nil {
		t.Error("want the error of the cancelled context")
	}
	if logs.Len() != 0 {
		t.Errorf("want no log line, got\n%s", logs.String())
	}
}

func TestTriggerRefusesADayThatIsNotOver(t *testing.T) {
	dir := t.TempDir()
	for n := -1; n <= 1; n++ {
		fixtureDay(t, dir, daysAgo(n))
	}
	w := open(t)
	h := ga4import.TriggerHandler(catchUpImporter(t, config.GA4{FixtureDir: dir}, "ga4export", w, at(catchUpToday, 23, 59)))
	for _, day := range []time.Time{daysAgo(0), daysAgo(-1)} {
		rec := post(h, "?date="+day.Format("2006-01-02"))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), day.Format("2006-01-02")) {
			t.Errorf("%s: status %d body %q, want 400 with the date", day.Format("2006-01-02"), rec.Code, rec.Body.String())
		}
	}
	if got := runDays(t, w); len(got) != 0 {
		t.Errorf("runs = %v, want none", got)
	}
	if rec := post(h, "?date="+daysAgo(1).Format("2006-01-02")); rec.Code != http.StatusOK {
		t.Errorf("yesterday: status %d body %q, want 200", rec.Code, rec.Body.String())
	}
}
