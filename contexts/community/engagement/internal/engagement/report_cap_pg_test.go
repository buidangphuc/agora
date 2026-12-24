package engagement_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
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

func TestParallelReportsNeverPassTheOpenReportCap(t *testing.T) {
	ctx := context.Background()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(ctx, url, store.Migrations()); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, url)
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

	errs := make([]error, 10)
	together := &countsTogether{PostgresReportRepository: repo}
	together.arrived.Add(len(errs))
	svc := engagement.NewReportService(together, auditx.NewGate(nil, nil), nil)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = svc.CreateReport(ctx, "reporter-1", uuid.NewString(), "scam", "")
		})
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
