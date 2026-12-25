package tagsweep

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
)

const (
	BatchSize              = 100
	MaxConsecutiveFailures = 5
)

type Store interface {
	PendingTags(ctx context.Context, after string, limit int) ([]index.PendingTags, error)
	SetTags(ctx context.Context, p index.PendingTags, t index.Tags) (bool, error)
}

type Sweeper struct {
	store      Store
	classifier taxonomy.Classifier
	logger     *slog.Logger
	after      string
}

func New(store Store, classifier taxonomy.Classifier, logger *slog.Logger) *Sweeper {
	return &Sweeper{store: store, classifier: classifier, logger: logger}
}

type tally struct {
	healed, skipped, classifyFailed, writeFailed int
	consecutive                                  int
	writeErr                                     error
}

func (t *tally) failed() int { return t.classifyFailed + t.writeFailed }

func (s *Sweeper) Sweep(ctx context.Context) error {
	var t tally
	if err := s.walk(ctx, &t); err != nil {
		return fmt.Errorf("tag sweep: %w", err)
	}
	if t.healed+t.skipped+t.failed() == 0 {
		return nil
	}
	attrs := []any{
		"healed", t.healed, "skipped", t.skipped,
		"classify_failed", t.classifyFailed, "write_failed", t.writeFailed,
		"stopped_early", t.consecutive >= MaxConsecutiveFailures,
	}
	if t.writeErr != nil {
		attrs = append(attrs, "last_write_error", t.writeErr)
	}
	level := slog.LevelInfo
	if t.failed() > 0 {
		level = slog.LevelWarn
	}
	s.logger.Log(ctx, level, "tag sweep", attrs...)
	return nil
}

func (s *Sweeper) walk(ctx context.Context, t *tally) error {
	resumed := s.after != ""
	for {
		page, err := s.store.PendingTags(ctx, s.after, BatchSize)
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

func (s *Sweeper) heal(ctx context.Context, p index.PendingTags, t *tally) {
	res, err := s.classifier.Classify(ctx, listing(p))
	if err != nil {
		t.classifyFailed++
		t.consecutive++
		return
	}
	written, err := s.store.SetTags(ctx, p, tags(p, res))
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

func listing(p index.PendingTags) taxonomy.Listing {
	in := taxonomy.Listing{Title: p.Title, Description: p.Description, CategoryID: p.CategoryID}
	for _, k := range p.SKUs {
		in.Variants = append(in.Variants, taxonomy.Variant{
			ID: k.VariantID, Name: k.Name, SkuCode: k.SkuCode, Price: k.Price, Stock: k.Stock,
		})
	}
	return in
}

func tags(p index.PendingTags, res taxonomy.Classification) index.Tags {
	out := index.Tags{FacetTags: res.FacetTags, TagLabels: res.TagLabels, SKULabels: res.SKULabels}
	for _, k := range p.SKUs {
		attrs := []string{}
		for _, a := range k.Attrs {
			if group, _, _ := strings.Cut(a, ":"); variantoptions.List().HasGroup(group) {
				attrs = append(attrs, a)
			}
		}
		k.Attrs = append(attrs, res.VariantTags[k.VariantID]...)
		slices.Sort(k.Attrs)
		out.SKUs = append(out.SKUs, k)
	}
	return out
}
