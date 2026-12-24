package engagement_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type countsTogether struct {
	*store.PostgresReportRepository
	arrived sync.WaitGroup
}

func (r *countsTogether) CountOpenByReporter(ctx context.Context, reporterID string) (int, error) {
	n, err := r.PostgresReportRepository.CountOpenByReporter(ctx, reporterID)
	r.arrived.Done()
	r.arrived.Wait()
	return n, err
}

func holdReportCommits(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		CREATE TABLE commit_gate ();
		CREATE FUNCTION pass_commit_gate() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			LOCK TABLE commit_gate IN ACCESS SHARE MODE;
			RETURN NULL;
		END $$;
		CREATE CONSTRAINT TRIGGER hold_commit AFTER INSERT ON reports
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION pass_commit_gate()`); err != nil {
		t.Fatal(err)
	}
	gate, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gate.Rollback(ctx) })
	if _, err := gate.Exec(ctx, `LOCK TABLE commit_gate IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	return gate
}

func TestParallelReportsNeverPassTheOpenReportCap(t *testing.T) {
	ctx := context.Background()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(ctx, url, store.Migrations()); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	errs := make([]error, 10)
	cfg.MaxConns = int32(len(errs)) + 2
	cfg.ConnConfig.RuntimeParams["application_name"] = "report-cap"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := store.NewPostgresReportRepository(pool)
	for range 19 {
		if _, err := repo.CreateReport(ctx, store.Report{TargetType: "LISTING", TargetID: uuid.NewString(), ReasonCode: "scam", ReporterID: "reporter-1"}); err != nil {
			t.Fatal(err)
		}
	}

	commits := holdReportCommits(t, pool)

	together := &countsTogether{PostgresReportRepository: repo}
	together.arrived.Add(len(errs))
	svc := engagement.NewReportService(together, auditx.NewGate(nil, nil), nil)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = svc.CreateReport(ctx, "reporter-1", uuid.NewString(), "scam", "")
		})
	}
	testkit.Eventually(t, 30*time.Second, func() bool {
		var blocked int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE application_name = 'report-cap' AND wait_event_type = 'Lock'`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		return blocked == len(errs)
	})
	if err := commits.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	stored := 0
	for _, err := range errs {
		switch {
		case err == nil:
			stored++
		case !errors.Is(err, engagement.ErrReportCapReached):
			t.Errorf("a refused report = %v, want ErrReportCapReached", err)
		}
	}
	if stored != 1 {
		t.Errorf("%d of 10 parallel reports were accepted, want 1", stored)
	}
	if n, err := repo.CountOpenByReporter(ctx, "reporter-1"); err != nil || n != 20 {
		t.Errorf("open reports = %d err %v, want 20", n, err)
	}
}
