package store

import "context"

type L1Result struct {
	Feature   string
	Passed    int32
	Total     int32
	Tolerated float64
}

func (s *Store) RecordL1Run(ctx context.Context, runID, commit, suite string, results []L1Result) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, r := range results {
		if _, err := tx.Exec(ctx, `
INSERT INTO eval_l1_runs (run_id, feature, commit_sha, suite, passed, total, tolerated_failure_rate)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (run_id, feature, scenario) DO UPDATE SET commit_sha = EXCLUDED.commit_sha, suite = EXCLUDED.suite,
  passed = EXCLUDED.passed, total = EXCLUDED.total, tolerated_failure_rate = EXCLUDED.tolerated_failure_rate, created_at = NOW()`,
			runID, r.Feature, commit, suite, r.Passed, r.Total, r.Tolerated); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
