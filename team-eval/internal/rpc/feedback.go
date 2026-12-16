package rpc

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"

	evalv1 "github.com/buidangphuc/team-eval/generated/platform/eval/v1"
	"github.com/buidangphuc/team-eval/internal/store"
)

const (
	scopeAIUse        = "ai:use"
	maxFeedbackReqLen = 128
	defaultPendingTTL = 24 * time.Hour
)

type ConsentLookup interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type FeedbackDeps struct {
	Pool        *pgxpool.Pool
	Consent     ConsentLookup
	UserHMACKey string
	PendingTTL  time.Duration
}

type FeedbackService struct {
	evalv1.UnimplementedFeedbackServiceServer
	pool       *pgxpool.Pool
	consent    ConsentLookup
	key        []byte
	pendingTTL time.Duration
}

func NewFeedbackService(d FeedbackDeps) *FeedbackService {
	ttl := d.PendingTTL
	if ttl <= 0 {
		ttl = defaultPendingTTL
	}
	return &FeedbackService{pool: d.Pool, consent: d.Consent, key: []byte(d.UserHMACKey), pendingTTL: ttl}
}

func (s *FeedbackService) userHMAC(userID string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(userID))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *FeedbackService) RecordAssistantFeedback(ctx context.Context, req *evalv1.RecordAssistantFeedbackRequest) (*evalv1.RecordAssistantFeedbackResponse, error) {
	p, err := auth.RequireScopesAllowAnonymous(ctx, scopeAIUse)
	if err != nil {
		return nil, err
	}
	n := len(req.GetRequestId())
	if n == 0 || n > maxFeedbackReqLen {
		return nil, status.Error(codes.InvalidArgument, "invalid request_id")
	}
	notFound := status.Error(codes.NotFound, "request not found")
	if p.ID == "" {
		return nil, notFound
	}
	owner := s.userHMAC(p.ID)
	var traceID string
	var snapshots int
	err = s.pool.QueryRow(ctx, `
SELECT COALESCE((SELECT trace_id FROM eval_trace_snapshots WHERE request_id = $1 AND user_hmac = $2 LIMIT 1), ''),
       (SELECT count(*) FROM eval_trace_snapshots WHERE request_id = $1)`,
		req.GetRequestId(), owner).Scan(&traceID, &snapshots)
	if err != nil {
		return nil, status.Error(codes.Internal, "read snapshot")
	}
	if traceID == "" && snapshots > 0 {
		return nil, notFound
	}
	granted, err := s.consent.GetUserConsent(ctx, p.ID)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "consent unavailable")
	}
	if !granted {
		return &evalv1.RecordAssistantFeedbackResponse{}, nil
	}
	verdict := "fail"
	if req.GetHelpful() {
		verdict = "pass"
	}
	if traceID == "" {
		st := store.New(s.pool)
		now := time.Now()
		if err := st.AddPendingFeedback(ctx, req.GetRequestId(), p.ID, owner, verdict, now.Add(s.pendingTTL)); err != nil {
			return nil, status.Error(codes.Internal, "store feedback")
		}
		if err := st.ResolvePendingFeedback(ctx, now); err != nil {
			return nil, status.Error(codes.Internal, "store feedback")
		}
		return &evalv1.RecordAssistantFeedbackResponse{Stored: true}, nil
	}
	if _, err := s.pool.Exec(ctx, `
INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source)
VALUES ($1, $2, 'helpful', $3, 'covert', 'buyer_thumb')
ON CONFLICT (trace_id, labeler_id) WHERE source = 'buyer_thumb'
DO UPDATE SET verdict = EXCLUDED.verdict, created_at = NOW()`, p.ID, traceID, verdict); err != nil {
		return nil, status.Error(codes.Internal, "store feedback")
	}
	return &evalv1.RecordAssistantFeedbackResponse{Stored: true}, nil
}
