package rpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const (
	scopeAdmin = "eval.admin"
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
