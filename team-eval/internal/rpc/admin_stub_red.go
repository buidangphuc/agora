package rpc

import (
	"github.com/jackc/pgx/v5/pgxpool"

	evalv1 "github.com/buidangphuc/team-eval/generated/platform/eval/v1"
	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type AdminDeps struct {
	Pool     *pgxpool.Pool
	Langfuse langfuse.API
}

type AdminService struct {
	evalv1.UnimplementedEvalAdminServiceServer
}

func NewAdminService(AdminDeps) *AdminService { return &AdminService{} }
