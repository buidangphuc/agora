package rpc

import (
	"context"
	"errors"
	"log/slog"
	"math"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/staff"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

// StaffHandler implements identityv1.StaffServiceServer.
type StaffHandler struct {
	identityv1.UnimplementedStaffServiceServer
	svc    *staff.Service
	logger *slog.Logger
}

func NewStaffHandler(svc *staff.Service, logger *slog.Logger) *StaffHandler {
	return &StaffHandler{svc: svc, logger: orDefault(logger)}
}

func (h *StaffHandler) fail(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrConflict):
		return status.Error(codes.AlreadyExists, "account already exists")
	case errors.Is(err, store.ErrGroupNameTaken):
		return status.Error(codes.AlreadyExists, "group name already used")
	case errors.Is(err, store.ErrStaffState):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, store.ErrNotActiveOwner):
		return status.Error(codes.PermissionDenied, store.ErrNotActiveOwner.Error())
	case errors.Is(err, store.ErrUnknownGroup):
		return status.Error(codes.InvalidArgument, "unknown group")
	}
	return statusErr(ctx, h.logger, err)
}

func (h *StaffHandler) failGroup(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return status.Error(codes.NotFound, "unknown group")
	}
	return h.fail(ctx, err)
}

func (h *StaffHandler) CreateStaff(ctx context.Context, req *identityv1.CreateStaffRequest) (*identityv1.CreateStaffResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	member, password, err := h.svc.CreateStaff(ctx, p.ID, req.GetIdentifier(), req.GetDisplayName(), req.GetGroupIds())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.CreateStaffResponse{Member: toStaffMember(member), OneTimePassword: password}, nil
}

func (h *StaffHandler) ListStaff(ctx context.Context, req *identityv1.ListStaffRequest) (*identityv1.ListStaffResponse, error) {
	if _, err := auth.RequireScopes(ctx, staffperm.StaffManage); err != nil {
		return nil, err
	}
	members, next, err := h.svc.ListStaff(ctx, req.GetPage().GetCursor(), int(req.GetPage().GetPageSize()))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*identityv1.StaffMember, 0, len(members))
	for _, m := range members {
		out = append(out, toStaffMember(m))
	}
	return &identityv1.ListStaffResponse{Members: out, Page: &commonv1.PageResponse{NextCursor: next, Total: -1}}, nil
}

func (h *StaffHandler) SetStaffGroups(ctx context.Context, req *identityv1.SetStaffGroupsRequest) (*identityv1.SetStaffGroupsResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	member, revoked, err := h.svc.SetStaffGroups(ctx, p.ID, req.GetUserId(), req.GetGroupIds())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.SetStaffGroupsResponse{Member: toStaffMember(member), SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func (h *StaffHandler) CreateStaffGroup(ctx context.Context, req *identityv1.CreateStaffGroupRequest) (*identityv1.CreateStaffGroupResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	g, err := h.svc.CreateGroup(ctx, p.ID, req.GetName(), req.GetDescription(), req.GetPermissions())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.CreateStaffGroupResponse{Group: toStaffGroup(g)}, nil
}

func (h *StaffHandler) ListStaffGroups(ctx context.Context, _ *identityv1.ListStaffGroupsRequest) (*identityv1.ListStaffGroupsResponse, error) {
	if _, err := auth.RequireScopes(ctx, staffperm.StaffManage); err != nil {
		return nil, err
	}
	groups, err := h.svc.ListGroups(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*identityv1.StaffGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, toStaffGroup(g))
	}
	return &identityv1.ListStaffGroupsResponse{Groups: out}, nil
}

func (h *StaffHandler) UpdateStaffGroup(ctx context.Context, req *identityv1.UpdateStaffGroupRequest) (*identityv1.UpdateStaffGroupResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	g, revoked, err := h.svc.UpdateGroup(ctx, p.ID, req.GetGroupId(), req.GetName(), req.GetDescription(), req.GetPermissions())
	if err != nil {
		return nil, h.failGroup(ctx, err)
	}
	return &identityv1.UpdateStaffGroupResponse{Group: toStaffGroup(g), SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func (h *StaffHandler) ArchiveStaffGroup(ctx context.Context, req *identityv1.ArchiveStaffGroupRequest) (*identityv1.ArchiveStaffGroupResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	revoked, err := h.svc.ArchiveGroup(ctx, p.ID, req.GetGroupId())
	if err != nil {
		return nil, h.failGroup(ctx, err)
	}
	return &identityv1.ArchiveStaffGroupResponse{SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func (h *StaffHandler) GetStaff(ctx context.Context, req *identityv1.GetStaffRequest) (*identityv1.GetStaffResponse, error) {
	if _, err := auth.RequireScopes(ctx, staffperm.StaffManage); err != nil {
		return nil, err
	}
	member, err := h.svc.GetStaff(ctx, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.GetStaffResponse{Member: toStaffMember(member)}, nil
}

func (h *StaffHandler) EndStaff(ctx context.Context, req *identityv1.EndStaffRequest) (*identityv1.EndStaffResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	member, revoked, err := h.svc.EndStaff(ctx, p.ID, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.EndStaffResponse{Member: toStaffMember(member), SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func (h *StaffHandler) RestoreStaff(ctx context.Context, req *identityv1.RestoreStaffRequest) (*identityv1.RestoreStaffResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	member, password, err := h.svc.RestoreStaff(ctx, p.ID, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.RestoreStaffResponse{Member: toStaffMember(member), OneTimePassword: password}, nil
}

func (h *StaffHandler) ResetStaffPassword(ctx context.Context, req *identityv1.ResetStaffPasswordRequest) (*identityv1.ResetStaffPasswordResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	password, revoked, err := h.svc.ResetPassword(ctx, p.ID, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.ResetStaffPasswordResponse{OneTimePassword: password, SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func (h *StaffHandler) SetOwner(ctx context.Context, req *identityv1.SetOwnerRequest) (*identityv1.SetOwnerResponse, error) {
	p, err := auth.RequireScopes(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	member, revoked, err := h.svc.SetOwner(ctx, p.ID, req.GetUserId(), req.GetOwner())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &identityv1.SetOwnerResponse{Member: toStaffMember(member), SessionsRevoked: int32(min(revoked, math.MaxInt32))}, nil
}

func toStaffGroup(g store.StaffGroup) *identityv1.StaffGroup {
	return &identityv1.StaffGroup{
		Id: g.ID, Name: g.Name, Description: g.Description, Permissions: g.Permissions,
		MemberCount: int32(min(g.MemberCount, math.MaxInt32)), CreatedAt: timestamppb.New(g.CreatedAt),
	}
}

func toStaffMember(m store.StaffMember) *identityv1.StaffMember {
	out := &identityv1.StaffMember{
		UserId: m.User.ID, DisplayName: m.User.DisplayName, LoginHint: identity.LoginHint(m.User),
		Status: protoUserStatus(m.User.Status), CreatedAt: timestamppb.New(m.User.CreatedAt),
		IsOwner: m.User.IsOwner(), EmploymentEnded: m.User.EmploymentEnded(),
	}
	for _, g := range m.Groups {
		out.Groups = append(out.Groups, &identityv1.StaffGroupRef{Id: g.ID, Name: g.Name})
	}
	if !m.LastLoginAt.IsZero() {
		out.LastLoginAt = timestamppb.New(m.LastLoginAt)
	}
	return out
}
