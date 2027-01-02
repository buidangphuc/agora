package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const (
	scopeLabel      = "eval.label"
	maxCritique     = 2000
	maxEditedAnswer = 8000
)

type LabelingDeps struct {
	Pool     *pgxpool.Pool
	Langfuse langfuse.API
	Metrics  *metrics.Metrics
}

type LabelingService struct {
	evalv1.UnimplementedLabelingServiceServer
	store   *store.Store
	metrics *metrics.Metrics
}

func NewLabelingService(d LabelingDeps) *LabelingService {
	return &LabelingService{store: store.New(d.Pool), metrics: d.Metrics}
}

func viewerOf(p auth.Principal) store.Viewer {
	if p.HasScope(scopeAdmin) {
		return store.ViewerAdmin
	}
	return store.ViewerLabeler
}

type cardJSON struct {
	Title    string `json:"title"`
	Price    int64  `json:"price"`
	Currency string `json:"currency"`
	ImageURL string `json:"image_url"`
}

func (s *LabelingService) NextTask(ctx context.Context, _ *evalv1.NextTaskRequest) (*evalv1.NextTaskResponse, error) {
	p, err := auth.RequireScopesAllowAnonymous(ctx, scopeLabel)
	if err != nil {
		return nil, err
	}
	if p.ID == "" {
		return nil, status.Error(codes.NotFound, "labeler not found")
	}
	tv, err := s.store.NextTask(ctx, p.ID, viewerOf(p))
	if err != nil {
		return nil, status.Error(codes.Internal, "read queue")
	}
	if tv == nil {
		return &evalv1.NextTaskResponse{}, nil
	}
	var cards []cardJSON
	if len(tv.Cards) > 0 {
		if err := json.Unmarshal(tv.Cards, &cards); err != nil {
			return nil, status.Error(codes.Internal, "read cards")
		}
	}
	task := &evalv1.BlindTask{TaskId: tv.TaskID, Question: tv.Question, Answer: tv.Answer, Context: tv.Context}
	for _, c := range cards {
		task.Cards = append(task.Cards, &evalv1.Card{Title: c.Title, Price: c.Price, Currency: c.Currency, ImageUrl: c.ImageURL})
	}
	return &evalv1.NextTaskResponse{Task: task, Remaining: tv.Remaining}, nil
}

func (s *LabelingService) SubmitLabel(ctx context.Context, r *evalv1.SubmitLabelRequest) (*evalv1.SubmitLabelResponse, error) {
	p, err := auth.RequireScopes(ctx, scopeLabel)
	if err != nil {
		return nil, err
	}
	var verdict code.Verdict
	switch r.GetVerdict() {
	case evalv1.Verdict_VERDICT_PASS:
		verdict = code.VerdictPass
	case evalv1.Verdict_VERDICT_FAIL:
		verdict = code.VerdictFail
		if r.GetCritique() == "" {
			return nil, refuse(codes.InvalidArgument, "CRITIQUE_REQUIRED", "critique required on fail", onField("critique"))
		}
	default:
		return nil, refuse(codes.InvalidArgument, "VERDICT_REQUIRED", "verdict is required", onField("verdict"))
	}
	if utf8.RuneCountInString(r.GetCritique()) > maxCritique {
		return nil, refuse(codes.InvalidArgument, "CRITIQUE_LENGTH", "critique too long", maxField("critique", maxCritique))
	}
	if utf8.RuneCountInString(r.GetEditedAnswer()) > maxEditedAnswer {
		return nil, refuse(codes.InvalidArgument, "EDITED_ANSWER_LENGTH", "edited_answer too long", maxField("edited_answer", maxEditedAnswer))
	}
	if _, err := uuid.Parse(r.GetTaskId()); err != nil {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	err = s.store.SubmitLabel(ctx, store.NewLabel{
		TaskID: r.GetTaskId(), Labeler: p.ID, Verdict: verdict, Critique: r.GetCritique(), EditedAnswer: r.GetEditedAnswer(),
	}, viewerOf(p))
	switch {
	case errors.Is(err, store.ErrTaskNotFound):
		return nil, status.Error(codes.NotFound, "task not found")
	case errors.Is(err, store.ErrTaskAnswered):
		return nil, refuse(codes.AlreadyExists, "TASK_ANSWERED", "task already answered", nil)
	case err != nil:
		return nil, status.Error(codes.Internal, "store label")
	}
	s.metrics.LabelSubmitted(string(code.ModeBlind), string(code.SourceBatch))
	return &evalv1.SubmitLabelResponse{}, nil
}
