package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

const trackingPurgeInterval = 24 * time.Hour

func trackingRetention(w *duckdb.Writer, months int, logger *slog.Logger) (lifecycle.Component, error) {
	return lifecycle.Every(trackingPurgeInterval, func(ctx context.Context) error {
		before := retentionCutoff(time.Now().UTC(), months)
		events, sessions, err := w.PurgeTracking(ctx, before)
		if err != nil {
			return fmt.Errorf("tracking retention: %w", err)
		}
		logger.InfoContext(ctx, "tracking retention purge", "before", before, "events_deleted", events, "sessions_deleted", sessions)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
}

func retentionCutoff(now time.Time, months int) time.Time {
	cutoff := now.AddDate(0, -months, 0)
	if cutoff.Day() != now.Day() {
		return cutoff.AddDate(0, 0, -cutoff.Day())
	}
	return cutoff
}
