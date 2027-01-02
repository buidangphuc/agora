package rpc

import (
	"context"
	crand "crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sampling"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const (
	maxBatchSize = 500
	maxRatio     = 0.5
	fetchWorkers = 8
)

var (
	criteria = []string{"relevance", "groundedness", "safety_scope", "language_tone"}
	features = []string{"price", "stock", "returns", "cod", "general"}
)

func badRatio(r float64) bool { return math.IsNaN(r) || r < 0 || r > maxRatio }

func validate(r *evalv1.CreateBatchRequest) error {
	switch {
	case r.GetSize() < 1 || r.GetSize() > maxBatchSize:
		return refuse(codes.InvalidArgument, "BATCH_SIZE_RANGE", "size must be 1..500",
			map[string]string{"field": "size", "min": "1", "max": strconv.Itoa(maxBatchSize)})
	case badRatio(r.GetGoldRatio()):
		return badRatioField("gold_ratio")
	case badRatio(r.GetRepeatRatio()):
		return badRatioField("repeat_ratio")
	case badRatio(r.GetDoubleRatio()):
		return badRatioField("double_ratio")
	case r.GetAudience() < evalv1.Audience_AUDIENCE_SYNTHETIC || r.GetAudience() > evalv1.Audience_AUDIENCE_BOTH:
		return refuse(codes.InvalidArgument, "AUDIENCE_REQUIRED", "audience is required", onField("audience"))
	case !slices.Contains(criteria, r.GetCriterion()):
		return refuse(codes.InvalidArgument, "CRITERION_UNKNOWN", "unknown criterion", onField("criterion"))
	}
	for _, f := range r.GetFeatures() {
		if !slices.Contains(features, f) {
			return refuse(codes.InvalidArgument, "FEATURE_UNKNOWN", "unknown feature", onField("features"))
		}
	}
	return nil
}

func badRatioField(name string) error {
	return refuse(codes.InvalidArgument, "BATCH_RATIO_RANGE", "ratios must be 0..0.5",
		map[string]string{"field": name, "max": strconv.FormatFloat(maxRatio, 'f', -1, 64)})
}

func audienceOf(a evalv1.Audience) (sampling.Audience, code.Audience) {
	switch a {
	case evalv1.Audience_AUDIENCE_REAL:
		return sampling.AudienceReal, code.Audience(enumtext.Of(a))
	case evalv1.Audience_AUDIENCE_BOTH:
		return sampling.AudienceBoth, code.Audience(enumtext.Of(a))
	default:
		return sampling.AudienceSynthetic, code.AudienceSynthetic
	}
}

type batchDraft struct {
	req       *evalv1.CreateBatchRequest
	createdBy string
	audience  sampling.Audience
	audName   code.Audience
	pool      []sampling.Candidate
	hmacOf    map[string]string
	toFetch   []store.NewItem
	consensus []store.NewItem
	items     []store.NewItem
	batchID   string
}

type batchStep struct {
	name    string
	run     func(*AdminService, context.Context, *batchDraft) error
	code    codes.Code
	message string
}

var batchSteps = []batchStep{
	{"draw_sample", (*AdminService).drawSample, codes.Internal, "read snapshots"},
	{"pick_gold", (*AdminService).pickGold, codes.Internal, "read gold pool"},
	{"fetch_text", (*AdminService).fetchText, codes.Unavailable, "langfuse unavailable"},
	{"add_doubles", (*AdminService).addDoubles, codes.Unavailable, "langfuse unavailable"},
	{"store_batch", (*AdminService).storeBatch, codes.Internal, "store batch"},
}

func (s *AdminService) CreateBatch(ctx context.Context, r *evalv1.CreateBatchRequest) (*evalv1.CreateBatchResponse, error) {
	p, err := auth.RequireScopes(ctx, scopeAdmin)
	if err != nil {
		return nil, err
	}
	if err := validate(r); err != nil {
		return nil, err
	}
	d := &batchDraft{req: r, createdBy: p.ID}
	d.audience, d.audName = audienceOf(r.GetAudience())
	for _, step := range batchSteps {
		if err := step.run(s, ctx, d); err != nil {
			slog.ErrorContext(ctx, "create batch failed", "step", step.name, "error", err)
			return nil, status.Error(step.code, step.message)
		}
	}
	return &evalv1.CreateBatchResponse{BatchId: d.batchID}, nil
}

func (s *AdminService) drawSample(ctx context.Context, d *batchDraft) error {
	snaps, err := s.store.SnapshotTraces(ctx)
	if err != nil {
		return err
	}
	d.pool = make([]sampling.Candidate, 0, len(snaps))
	d.hmacOf = make(map[string]string, len(snaps))
	for _, sn := range snaps {
		d.hmacOf[sn.TraceID] = sn.UserHMAC
		d.pool = append(d.pool, sampling.CandidateFromTrace(langfuse.Trace{ID: sn.TraceID, Tags: sn.Tags}))
	}
	for _, c := range sampling.Draw(d.pool, int(d.req.GetSize()), d.audience, d.req.GetFeatures(), newRNG()) {
		d.toFetch = append(d.toFetch, store.NewItem{TraceID: c.TraceID, Synthetic: c.Synthetic, UserHMAC: d.hmacOf[c.TraceID]})
	}
	return nil
}

func (s *AdminService) pickGold(ctx context.Context, d *batchDraft) error {
	if d.req.GetGoldRatio() <= 0 {
		return nil
	}
	criterion := d.req.GetCriterion()
	taken := traceSet(d.toFetch)
	handGold, err := s.store.HandGold(ctx, criterion)
	if err != nil {
		return err
	}
	for _, g := range handGold {
		if taken[g.TraceID] {
			continue
		}
		taken[g.TraceID] = true
		d.toFetch = append(d.toFetch, store.NewItem{TraceID: g.TraceID, Synthetic: true, Kind: code.ItemGold, Expected: g.Expected})
	}
	stats, err := s.store.LabelerReliability(ctx)
	if err != nil {
		return err
	}
	metricsOf := make(map[string]reliability.Metrics, len(stats))
	for _, l := range stats {
		metricsOf[l.LabelerID] = l.Metrics
	}
	consensus, err := s.store.ConsensusGold(ctx, criterion, func(labeler string) float64 {
		return reliability.Weight(metricsOf[labeler], s.th)
	})
	if err != nil {
		return err
	}
	for _, it := range consensus {
		if taken[it.TraceID] {
			continue
		}
		taken[it.TraceID] = true
		d.consensus = append(d.consensus, it)
	}
	return nil
}

func (s *AdminService) fetchText(ctx context.Context, d *batchDraft) error {
	items, err := s.withText(ctx, d.toFetch)
	if err != nil {
		return err
	}
	d.items = append(items, d.consensus...)
	return nil
}

func (s *AdminService) addDoubles(ctx context.Context, d *batchDraft) error {
	if d.audience == sampling.AudienceReal {
		return nil
	}
	used := traceSet(d.items)
	wanted := d.req.GetFeatures()
	var ids []string
	for _, c := range d.pool {
		if !c.Synthetic || used[c.TraceID] || len(wanted) > 0 && !slices.Contains(wanted, c.Feature) {
			continue
		}
		ids = append(ids, c.TraceID)
	}
	chosen := queue.DrawDoubles(ids, d.req.GetDoubleRatio(), int(d.req.GetSize()), newRNG())
	doubles := make([]store.NewItem, 0, len(chosen))
	for _, id := range chosen {
		doubles = append(doubles, store.NewItem{TraceID: id, Synthetic: true, Kind: code.ItemDouble, UserHMAC: d.hmacOf[id]})
	}
	doubles, err := s.withText(ctx, doubles)
	if err != nil {
		return err
	}
	d.items = append(d.items, doubles...)
	return nil
}

func (s *AdminService) storeBatch(ctx context.Context, d *batchDraft) error {
	r := d.req
	id, err := s.store.CreateBatch(ctx, store.NewBatch{
		Size: r.GetSize(), Criterion: r.GetCriterion(), Audience: d.audName, Features: r.GetFeatures(),
		GoldRatio: r.GetGoldRatio(), RepeatRatio: r.GetRepeatRatio(), DoubleRatio: r.GetDoubleRatio(), CreatedBy: d.createdBy,
	}, d.items)
	d.batchID = id
	return err
}

func traceSet(items []store.NewItem) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, it := range items {
		set[it.TraceID] = true
	}
	return set
}

func (s *AdminService) withText(ctx context.Context, wanted []store.NewItem) ([]store.NewItem, error) {
	if len(wanted) > 0 && s.lf == nil {
		return nil, errors.New("langfuse trace reader not configured")
	}
	items := slices.Clone(wanted)
	errs := make([]error, len(items))
	sem := make(chan struct{}, fetchWorkers)
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			it := &items[i]
			tr, err := s.lf.GetTrace(ctx, it.TraceID)
			if err != nil {
				errs[i] = fmt.Errorf("trace %s: %w", it.TraceID, err)
				return
			}
			it.Question, it.Answer, it.Cards, it.Context = tr.Question, tr.Answer, tr.Cards, tr.Context
		}()
	}
	wg.Wait()
	failed := slices.DeleteFunc(errs, func(err error) bool { return err == nil })
	if len(failed) > 0 {
		return nil, fmt.Errorf("%d of %d traces not read, first: %w", len(failed), len(items), failed[0])
	}
	return items, nil
}

func newRNG() *rand.Rand {
	var seed [32]byte
	_, _ = crand.Read(seed[:])
	return rand.New(rand.NewChaCha8(seed)) //nolint:gosec
}
