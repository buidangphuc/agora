package rpc

import (
	"github.com/jackc/pgx/v5/pgxpool"

	evalv1 "github.com/buidangphuc/team-eval/generated/platform/eval/v1"
	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type LabelingDeps struct {
	Pool     *pgxpool.Pool
	Langfuse langfuse.API
}

type LabelingService struct {
	evalv1.UnimplementedLabelingServiceServer
}

func NewLabelingService(LabelingDeps) *LabelingService { return &LabelingService{} }
