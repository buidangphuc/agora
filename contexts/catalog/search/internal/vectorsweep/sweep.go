package vectorsweep

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

const (
	BatchSize              = 100
	MaxConsecutiveFailures = 5
)

type Store interface {
	PendingVectors(ctx context.Context, after string, limit int) ([]index.PendingVector, error)
	SetVector(ctx context.Context, p index.PendingVector, vec []float32) (bool, error)
}

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

type Sweeper struct {
	store    Store
	embedder Embedder
	logger   *slog.Logger
	after    string
}

func New(store Store, embedder Embedder, logger *slog.Logger) *Sweeper {
	return &Sweeper{store: store, embedder: embedder, logger: logger}
}

type tally struct {
	healed, skipped, embedFailed, writeFailed int
	consecutive                               int
	writeErr                                  error
}

func (t *tally) failed() int { return t.embedFailed + t.writeFailed }

func (s *Sweeper) Sweep(ctx context.Context) error {
	var t tally
	if err := s.walk(ctx, &t); err != nil {
		return fmt.Errorf("vector sweep: %w", err)
	}
	if t.healed+t.skipped+t.failed() == 0 {
		return nil
	}
	attrs := []any{
		"healed", t.healed, "skipped", t.skipped,
		"embed_failed", t.embedFailed, "write_failed", t.writeFailed,
		"stopped_early", t.consecutive >= MaxConsecutiveFailures,
	}
	if t.writeErr != nil {
		attrs = append(attrs, "last_write_error", t.writeErr)
	}
	level := slog.LevelInfo
	if t.failed() > 0 {
		level = slog.LevelWarn
	}
	s.logger.Log(ctx, level, "vector sweep", attrs...)
	return nil
}

func (s *Sweeper) walk(ctx context.Context, t *tally) error {
	resumed := s.after != ""
	for {
		page, err := s.store.PendingVectors(ctx, s.after, BatchSize)
		if err != nil {
			return err
		}
		for _, p := range page {
			s.heal(ctx, p, t)
			if err := ctx.Err(); err != nil {
				return err
			}
			s.after = p.ID
			if t.consecutive >= MaxConsecutiveFailures {
				return nil
			}
		}
		if len(page) == BatchSize {
			continue
		}
		s.after = ""
		if !resumed {
			return nil
		}
		resumed = false
	}
}

func (s *Sweeper) heal(ctx context.Context, p index.PendingVector, t *tally) {
	text := index.EmbedText(p.Title, p.Description)
	if text == "" {
		t.skipped++
		return
	}
	vec, err := s.embedder.Embed(ctx, text)
	if err != nil || len(vec) == 0 {
		t.embedFailed++
		t.consecutive++
		return
	}
	written, err := s.store.SetVector(ctx, p, vec)
	if err != nil {
		t.writeFailed++
		t.writeErr = err
		t.consecutive++
		return
	}
	t.consecutive = 0
	if written {
		t.healed++
	} else {
		t.skipped++
	}
}
