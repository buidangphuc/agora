package rpc

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	evalv1 "github.com/buidangphuc/team-eval/generated/platform/eval/v1"
)

type ConsentLookup interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type FeedbackDeps struct {
	Pool        *pgxpool.Pool
	Consent     ConsentLookup
	UserHMACKey string
}

type FeedbackService struct {
	evalv1.UnimplementedFeedbackServiceServer
}

func NewFeedbackService(FeedbackDeps) *FeedbackService { return &FeedbackService{} }
