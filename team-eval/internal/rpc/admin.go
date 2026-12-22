package rpc

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"

	evalv1 "github.com/buidangphuc/team-eval/generated/platform/eval/v1"
	"github.com/buidangphuc/team-eval/internal/langfuse"
	"github.com/buidangphuc/team-eval/internal/metrics"
	"github.com/buidangphuc/team-eval/internal/queue"
	"github.com/buidangphuc/team-eval/internal/reliability"
	"github.com/buidangphuc/team-eval/internal/sampling"
	"github.com/buidangphuc/team-eval/internal/store"
)

const (
	scopeAdmin   = "eval.admin"
	maxBatchSize = 500
	maxRatio     = 0.5
	fetchWorkers = 8
)

var (
	criteria = []string{"relevance", "groundedness", "safety_scope", "language_tone"}
	features = []string{"price", "stock", "returns", "cod", "general"}
)

type AdminDeps struct {
	Pool       *pgxpool.Pool
	Langfuse   langfuse.API
	Metrics    *metrics.Metrics
	Thresholds reliability.Thresholds

	IngestLocker store.IngestLocker
}

type AdminService struct {
	evalv1.UnimplementedEvalAdminServiceServer
	store   *store.Store
	lf      langfuse.TraceGetter
	metrics *metrics.Metrics
	th      reliability.Thresholds
}

func NewAdminService(d AdminDeps) *AdminService {
	th := d.Thresholds
	if th == (reliability.Thresholds{}) {
		th = reliability.DefaultThresholds()
	}
	var opts []store.Option
	if d.IngestLocker != nil {
		opts = append(opts, store.WithIngestLocker(d.IngestLocker))
	}
	s := &AdminService{store: store.New(d.Pool, opts...), metrics: d.Metrics, th: th}
	if g, ok := d.Langfuse.(langfuse.TraceGetter); ok {
		s.lf = g
	}
	return s
}

func badRatio(r float64) bool { return math.IsNaN(r) || r < 0 || r > maxRatio }

func validate(r *evalv1.CreateBatchRequest) error {
	switch {
	case r.GetSize() < 1 || r.GetSize() > maxBatchSize:
		return status.Error(codes.InvalidArgument, "size must be 1..500")
	case badRatio(r.GetGoldRatio()) || badRatio(r.GetRepeatRatio()) || badRatio(r.GetDoubleRatio()):
		return status.Error(codes.InvalidArgument, "ratios must be 0..0.5")
	case r.GetAudience() < evalv1.Audience_AUDIENCE_SYNTHETIC || r.GetAudience() > evalv1.Audience_AUDIENCE_BOTH:
		return status.Error(codes.InvalidArgument, "audience is required")
	case !slices.Contains(criteria, r.GetCriterion()):
		return status.Error(codes.InvalidArgument, "unknown criterion")
	}
	for _, f := range r.GetFeatures() {
		if !slices.Contains(features, f) {
			return status.Error(codes.InvalidArgument, "unknown feature")
		}
	}
	return nil
}

func audienceOf(a evalv1.Audience) (sampling.Audience, string) {
	switch a {
	case evalv1.Audience_AUDIENCE_REAL:
		return sampling.AudienceReal, "real"
	case evalv1.Audience_AUDIENCE_BOTH:
		return sampling.AudienceBoth, "both"
	default:
		return sampling.AudienceSynthetic, "synthetic"
	}
}

func (s *AdminService) CreateBatch(ctx context.Context, r *evalv1.CreateBatchRequest) (*evalv1.CreateBatchResponse, error) {
	p, err := auth.RequireScopes(ctx, scopeAdmin)
	if err != nil {
		return nil, err
	}
	if err := validate(r); err != nil {
		return nil, err
	}
	snaps, err := s.store.SnapshotTraces(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "read snapshots")
	}
	pool := make([]sampling.Candidate, 0, len(snaps))
	hmacOf := make(map[string]string, len(snaps))
	for _, sn := range snaps {
		hmacOf[sn.TraceID] = sn.UserHMAC
		pool = append(pool, sampling.CandidateFromTrace(langfuse.Trace{ID: sn.TraceID, Tags: sn.Tags}))
	}
	aud, audName := audienceOf(r.GetAudience())
	drawn := sampling.Draw(pool, int(r.GetSize()), aud, r.GetFeatures(), newRNG())
	var hand []sampling.Candidate
	var handExpected map[string]string
	var consensus []store.NewItem
	if r.GetGoldRatio() > 0 {
		hand, handExpected, consensus, err = s.goldPool(ctx, r.GetCriterion(), drawn)
		if err != nil {
			return nil, status.Error(codes.Internal, "read gold pool")
		}
	}
	items, err := s.fetch(ctx, append(slices.Clone(drawn), hand...))
	if err != nil {
		return nil, status.Error(codes.Unavailable, "langfuse unavailable")
	}
	for i := range drawn {
		items[i].UserHMAC = hmacOf[items[i].TraceID]
	}
	for i := len(drawn); i < len(items); i++ {
		items[i].Kind = "gold"
		items[i].Expected = handExpected[items[i].TraceID]
	}
	items = append(items, consensus...)
	if aud != sampling.AudienceReal {
		extra, err := s.doubles(ctx, r, pool, items, hmacOf)
		if err != nil {
			return nil, status.Error(codes.Unavailable, "langfuse unavailable")
		}
		items = append(items, extra...)
	}
	id, err := s.store.CreateBatch(ctx, store.NewBatch{
		Size: r.GetSize(), Criterion: r.GetCriterion(), Audience: audName, Features: r.GetFeatures(),
		GoldRatio: r.GetGoldRatio(), RepeatRatio: r.GetRepeatRatio(), DoubleRatio: r.GetDoubleRatio(), CreatedBy: p.ID,
	}, items)
	if err != nil {
		return nil, status.Error(codes.Internal, "store batch")
	}
	return &evalv1.CreateBatchResponse{BatchId: id}, nil
}

func (s *AdminService) doubles(ctx context.Context, r *evalv1.CreateBatchRequest, pool []sampling.Candidate, taken []store.NewItem, hmacOf map[string]string) ([]store.NewItem, error) {
	used := make(map[string]bool, len(taken))
	for _, it := range taken {
		used[it.TraceID] = true
	}
	var ids []string
	byID := map[string]sampling.Candidate{}
	for _, c := range pool {
		if !c.Synthetic || used[c.TraceID] || len(r.GetFeatures()) > 0 && !slices.Contains(r.GetFeatures(), c.Feature) {
			continue
		}
		ids = append(ids, c.TraceID)
		byID[c.TraceID] = c
	}
	chosen := queue.DrawDoubles(ids, r.GetDoubleRatio(), int(r.GetSize()), newRNG())
	cands := make([]sampling.Candidate, 0, len(chosen))
	for _, id := range chosen {
		cands = append(cands, byID[id])
	}
	items, err := s.fetch(ctx, cands)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Kind = "double"
		items[i].UserHMAC = hmacOf[items[i].TraceID]
	}
	return items, nil
}

func (s *AdminService) goldPool(ctx context.Context, criterion string, drawn []sampling.Candidate) ([]sampling.Candidate, map[string]string, []store.NewItem, error) {
	taken := make(map[string]bool, len(drawn))
	for _, c := range drawn {
		taken[c.TraceID] = true
	}
	handGold, err := s.store.HandGold(ctx, criterion)
	if err != nil {
		return nil, nil, nil, err
	}
	var hand []sampling.Candidate
	expected := make(map[string]string, len(handGold))
	for _, g := range handGold {
		if taken[g.TraceID] {
			continue
		}
		taken[g.TraceID] = true
		hand = append(hand, sampling.Candidate{TraceID: g.TraceID, Synthetic: true})
		expected[g.TraceID] = g.Expected
	}
	stats, err := s.store.LabelerReliability(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	metricsOf := make(map[string]reliability.Metrics, len(stats))
	for _, l := range stats {
		metricsOf[l.LabelerID] = l.Metrics
	}
	consensus, err := s.store.ConsensusGold(ctx, criterion, func(labeler string) float64 {
		return reliability.Weight(metricsOf[labeler], s.th)
	})
	if err != nil {
		return nil, nil, nil, err
	}
	var out []store.NewItem
	for _, it := range consensus {
		if taken[it.TraceID] {
			continue
		}
		taken[it.TraceID] = true
		out = append(out, it)
	}
	return hand, expected, out, nil
}

func (s *AdminService) fetch(ctx context.Context, drawn []sampling.Candidate) ([]store.NewItem, error) {
	if len(drawn) > 0 && s.lf == nil {
		return nil, errors.New("langfuse trace reader not configured")
	}
	items := make([]store.NewItem, len(drawn))
	errs := make([]error, len(drawn))
	sem := make(chan struct{}, fetchWorkers)
	var wg sync.WaitGroup
	for i, c := range drawn {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			tr, err := s.lf.GetTrace(ctx, c.TraceID)
			if err != nil {
				errs[i] = fmt.Errorf("trace %s: %w", c.TraceID, err)
				return
			}
			items[i] = store.NewItem{TraceID: c.TraceID, Synthetic: c.Synthetic, Question: tr.Question, Answer: tr.Answer, Cards: tr.Cards, Context: tr.Context}
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *AdminService) GetBatchReport(ctx context.Context, r *evalv1.GetBatchReportRequest) (*evalv1.GetBatchReportResponse, error) {
	if _, err := auth.RequireScopes(ctx, scopeAdmin); err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(r.GetBatchId()); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid batch_id")
	}
	rep, err := s.store.BatchReport(ctx, r.GetBatchId())
	if errors.Is(err, store.ErrBatchNotFound) {
		return nil, status.Error(codes.NotFound, "batch not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "read report")
	}
	return &evalv1.GetBatchReportResponse{
		BatchId: r.GetBatchId(), Size: rep.Size, OrdinaryDone: rep.OrdinaryDone, ControlsDone: rep.ControlsDone,
		ShortfallDouble: rep.ShortfallDouble, ShortfallGold: rep.ShortfallGold,
	}, nil
}

func newRNG() *rand.Rand {
	var seed [32]byte
	_, _ = crand.Read(seed[:])
	return rand.New(rand.NewChaCha8(seed)) //nolint:gosec
}

const (
	defaultStatsPage = 50
	maxStatsPage     = 100
)

func pseudonym(labeler string) string {
	h := sha256.Sum256([]byte(labeler))
	return hex.EncodeToString(h[:8])
}

func (s *AdminService) ListLabelerStats(ctx context.Context, r *evalv1.ListLabelerStatsRequest) (*evalv1.ListLabelerStatsResponse, error) {
	if _, err := auth.RequireScopes(ctx, scopeAdmin); err != nil {
		return nil, err
	}
	size := int(r.GetPageSize())
	if size < 0 || size > maxStatsPage {
		return nil, status.Error(codes.InvalidArgument, "page_size must be 0..100")
	}
	if size == 0 {
		size = defaultStatsPage
	}
	offset := 0
	if t := r.GetPageToken(); t != "" {
		n, err := strconv.Atoi(t)
		if err != nil || n < 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid page_token")
		}
		offset = n
	}
	all, err := s.store.LabelerReliability(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "read labeler stats")
	}
	sort.Slice(all, func(i, j int) bool { return pseudonym(all[i].LabelerID) < pseudonym(all[j].LabelerID) })
	if offset > len(all) {
		offset = len(all)
	}
	end := min(offset+size, len(all))
	th := s.th
	resp := &evalv1.ListLabelerStatsResponse{}
	for _, l := range all[offset:end] {
		st := &evalv1.LabelerStat{
			LabelerPseudonym: pseudonym(l.LabelerID),
			ControlSamples:   int32(l.Metrics.ControlSamples() & math.MaxInt32),
			Weight:           reliability.Weight(l.Metrics, th),
		}
		st.GoldAccuracy, _ = l.Metrics.GoldAccuracy()
		st.SelfConsistency, _ = l.Metrics.SelfConsistency()
		if l.Metrics.Kappa != nil {
			st.Kappa = *l.Metrics.Kappa
		}
		resp.Stats = append(resp.Stats, st)
	}
	if end < len(all) {
		resp.NextPageToken = strconv.Itoa(end)
	}
	return resp, nil
}

const (
	scopeRun        = "eval.run"
	runnerPrincipal = "service-team-ai"
)

func validRun(r *evalv1.RecordEvalRunRequest) bool {
	if r.GetRunId() == "" || r.GetCommitSha() == "" {
		return false
	}
	for _, f := range r.GetResults() {
		t := f.GetToleratedFailureRate()
		if f.GetFeature() == "" || f.GetPassed() < 0 || f.GetTotal() < 0 || f.GetPassed() > f.GetTotal() ||
			math.IsNaN(t) || t < 0 || t > 1 {
			return false
		}
	}
	return true
}

func (s *AdminService) RecordEvalRun(ctx context.Context, r *evalv1.RecordEvalRunRequest) (*evalv1.RecordEvalRunResponse, error) {
	p, err := auth.RequireScopes(ctx, scopeRun)
	if err != nil {
		return nil, err
	}
	if p.Type != auth.TypeService || p.ID != runnerPrincipal {
		return nil, status.Error(codes.PermissionDenied, "eval.run is held only by service-team-ai")
	}
	if !validRun(r) {
		return nil, status.Error(codes.InvalidArgument, "invalid eval run")
	}
	rs := make([]store.L1Result, 0, len(r.GetResults()))
	for _, f := range r.GetResults() {
		rs = append(rs, store.L1Result{Feature: f.GetFeature(), Passed: f.GetPassed(), Total: f.GetTotal(), Tolerated: f.GetToleratedFailureRate()})
	}
	if err := s.store.RecordL1Run(ctx, r.GetRunId(), r.GetCommitSha(), r.GetSuite(), rs); err != nil {
		return nil, status.Error(codes.Internal, "store eval run")
	}
	for _, f := range r.GetResults() {
		s.metrics.SetPassRate(f.GetFeature(), f.GetPassed(), f.GetTotal())
	}
	return &evalv1.RecordEvalRunResponse{}, nil
}
