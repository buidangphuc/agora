package rpc

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	maxQueryBytes  = 64
	maxNoteChars   = 500
	statusInputMsg = "invalid input"
)

func callerReason(r identityv1.UserStatusReason) string {
	switch r {
	case identityv1.UserStatusReason_USER_STATUS_REASON_EMPLOYMENT_ENDED,
		identityv1.UserStatusReason_USER_STATUS_REASON_EMPLOYMENT_RESTORED:
		return ""
	}
	return enumtext.Of(r)
}

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	if _, err := auth.RequireUser(ctx); err != nil {
		return auth.Principal{}, err
	}
	return auth.RequireScopes(ctx, permission)
}

// UserLister is the read surface for admin listing.
type UserLister interface {
	ListUsers(ctx context.Context, f store.UserFilter, cursor string, limit int) ([]store.User, string, error)
	AccountStats(ctx context.Context, from time.Time, weeks int) (store.AccountStats, error)
}

// AccountAdminHandler implements identityv1.AccountAdminServiceServer.
type AccountAdminHandler struct {
	identityv1.UnimplementedAccountAdminServiceServer
	svc    *identity.AuthService
	users  UserLister
	logger *slog.Logger
}

func NewAccountAdminHandler(svc *identity.AuthService, users UserLister, logger *slog.Logger) *AccountAdminHandler {
	return &AccountAdminHandler{svc: svc, users: users, logger: orDefault(logger)}
}

func repoStatus(s identityv1.UserStatus) string {
	switch s {
	case identityv1.UserStatus_USER_STATUS_ACTIVE:
		return store.StatusActive
	case identityv1.UserStatus_USER_STATUS_RESTRICTED:
		return store.StatusRestricted
	case identityv1.UserStatus_USER_STATUS_SUSPENDED:
		return store.StatusSuspended
	case identityv1.UserStatus_USER_STATUS_BANNED:
		return store.StatusBanned
	case identityv1.UserStatus_USER_STATUS_DELETED:
		return store.StatusDeleted
	}
	return ""
}

func toAdminUser(u store.User) *identityv1.AdminUser {
	st := u.Status
	if st == "" {
		st = store.StatusActive
	}
	out := &identityv1.AdminUser{
		Id:           u.ID,
		DisplayName:  u.DisplayName,
		LoginHint:    identity.LoginHint(u),
		Roles:        u.Roles,
		Status:       protoUserStatus(st),
		StatusReason: u.StatusReason,
	}
	out.StatusChangeReason, _ = enumtext.Parse[identityv1.UserStatusReason](u.StatusReason)
	if !u.StatusUntil.IsZero() {
		out.StatusUntil = timestamppb.New(u.StatusUntil)
	}
	if !u.CreatedAt.IsZero() {
		out.CreatedAt = timestamppb.New(u.CreatedAt)
	}
	return out
}

func protoUserStatus(s string) identityv1.UserStatus {
	switch s {
	case store.StatusActive:
		return identityv1.UserStatus_USER_STATUS_ACTIVE
	case store.StatusRestricted:
		return identityv1.UserStatus_USER_STATUS_RESTRICTED
	case store.StatusSuspended:
		return identityv1.UserStatus_USER_STATUS_SUSPENDED
	case store.StatusBanned:
		return identityv1.UserStatus_USER_STATUS_BANNED
	case store.StatusDeleted:
		return identityv1.UserStatus_USER_STATUS_DELETED
	}
	return identityv1.UserStatus_USER_STATUS_UNSPECIFIED
}

func (h *AccountAdminHandler) ListUsers(ctx context.Context, req *identityv1.ListUsersRequest) (*identityv1.ListUsersResponse, error) {
	if _, err := requireStaff(ctx, staffperm.UserView); err != nil {
		return nil, err
	}
	if len(req.GetQuery()) > maxQueryBytes {
		return nil, status.Error(codes.InvalidArgument, "query too long")
	}
	login, _ := identity.ParseLoginID(req.GetQuery())
	users, next, err := h.users.ListUsers(ctx, store.UserFilter{Query: req.GetQuery(), Login: login, Status: repoStatus(req.GetStatus())},
		req.GetPage().GetCursor(), int(req.GetPage().GetPageSize()))
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	out := make([]*identityv1.AdminUser, 0, len(users))
	for _, u := range users {
		out = append(out, toAdminUser(u))
	}
	return &identityv1.ListUsersResponse{Users: out, Page: &commonv1.PageResponse{NextCursor: next, Total: -1}}, nil
}

func (h *AccountAdminHandler) SetUserStatus(ctx context.Context, req *identityv1.SetUserStatusRequest) (*identityv1.SetUserStatusResponse, error) {
	p, err := requireStaff(ctx, staffperm.UserSetStatus)
	if err != nil {
		return nil, err
	}
	reason := callerReason(req.GetReason())
	if reason == "" {
		return nil, status.Error(codes.InvalidArgument, statusInputMsg)
	}
	if utf8.RuneCountInString(req.GetNote()) > maxNoteChars {
		return nil, statusErr(ctx, h.logger, errStatusNoteTooLong)
	}
	var until *time.Time
	if req.GetUntil() != nil {
		t := req.GetUntil().AsTime()
		until = &t
	}
	res, err := h.svc.SetUserStatus(ctx, p.ID, req.GetUserId(), repoStatus(req.GetStatus()), reason, req.GetNote(), until)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	revoked := max(res.SessionsRevoked, 0)
	if revoked > math.MaxInt32 {
		revoked = math.MaxInt32
	}
	return &identityv1.SetUserStatusResponse{User: toAdminUser(res.User), SessionsRevoked: int32(revoked)}, nil
}

func (h *AccountAdminHandler) CreateLabeler(ctx context.Context, req *identityv1.CreateLabelerRequest) (*identityv1.CreateLabelerResponse, error) {
	p, err := requireStaff(ctx, staffperm.StaffManage)
	if err != nil {
		return nil, err
	}
	id, otp, err := h.svc.CreateLabeler(ctx, p.ID, req.GetIdentifier())
	if errors.Is(err, store.ErrConflict) {
		return nil, grpcx.Status(ctx, h.logger, err, staffErrTable)
	}
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.CreateLabelerResponse{UserId: id, OneTimePassword: otp}, nil
}
