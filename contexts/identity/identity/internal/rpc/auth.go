package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const maxRefreshTokenLen = 256

type AuthHandler struct {
	identityv1.UnimplementedAuthServiceServer
	svc *identity.AuthService

	resets *identity.PasswordResets
	logger *slog.Logger
}

func NewAuthHandler(svc *identity.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc, logger: slog.Default()}
}

func (h *AuthHandler) WithLogger(l *slog.Logger) *AuthHandler {
	if l != nil {
		h.logger = l
	}
	return h
}

func (h *AuthHandler) WithPasswordResets(r *identity.PasswordResets) *AuthHandler {
	h.resets = r
	return h
}

func (h *AuthHandler) Register(ctx context.Context, req *identityv1.RegisterRequest) (*identityv1.RegisterResponse, error) {
	res, err := h.svc.RegisterAccount(withClient(ctx), identity.NewAccount{
		Phone: req.GetPhone(), Password: req.GetPassword(), Role: req.GetRole(), DisplayName: req.GetDisplayName(), Email: req.GetEmail(),
		ReferralCode: req.GetReferralCode(), TermsVersion: req.GetTermsVersion(), PrivacyVersion: req.GetPrivacyVersion(),
	})
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.RegisterResponse{Result: toResult(res)}, nil
}

func (h *AuthHandler) GetMyAccount(ctx context.Context, _ *identityv1.GetMyAccountRequest) (*identityv1.GetMyAccountResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	u, err := h.svc.GetMyAccount(ctx, p.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "account not found")
		}
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.GetMyAccountResponse{
		UserId: u.ID, CreatedAt: timestamppb.New(u.CreatedAt),
		Email: u.Email, EmailVerified: !u.EmailVerifiedAt.IsZero(), PendingEmail: u.PendingEmail,
		Phone: u.Phone, DisplayName: u.DisplayName,
	}, nil
}

func (h *AuthHandler) UpdateMyProfile(ctx context.Context, req *identityv1.UpdateMyProfileRequest) (*identityv1.UpdateMyProfileResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	name, err := h.svc.UpdateMyProfile(ctx, p.ID, req.GetDisplayName())
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.UpdateMyProfileResponse{DisplayName: name}, nil
}

func (h *AuthHandler) Login(ctx context.Context, req *identityv1.LoginRequest) (*identityv1.LoginResponse, error) {
	res, err := h.svc.Login(withClient(ctx), req.GetIdentifier(), req.GetPassword())
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.LoginResponse{Result: toResult(res)}, nil
}

func (h *AuthHandler) RefreshSession(ctx context.Context, req *identityv1.RefreshSessionRequest) (*identityv1.RefreshSessionResponse, error) {
	tok := req.GetRefreshToken()
	if tok == "" || len(tok) > maxRefreshTokenLen {
		return nil, statusErr(ctx, h.logger, identity.ErrInvalidRefreshToken)
	}
	res, err := h.svc.RefreshSession(withClient(ctx), tok)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.RefreshSessionResponse{Result: toResult(res)}, nil
}

func (h *AuthHandler) ChangePassword(ctx context.Context, req *identityv1.ChangePasswordRequest) (*identityv1.ChangePasswordResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if id := req.GetUserId(); id != "" && id != p.ID {
		if me, gerr := h.svc.GetMyAccount(ctx, p.ID); gerr == nil && me.MustChangePassword {
			return nil, status.Error(codes.PermissionDenied, "cannot change another user's password")
		}
	}
	if err := h.svc.ChangePassword(ctx, p.ID, callerSID(ctx), req.GetOldPassword(), req.GetNewPassword()); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.ChangePasswordResponse{Success: true}, nil
}

func (h *AuthHandler) RequestPasswordReset(ctx context.Context, req *identityv1.RequestPasswordResetRequest) (*identityv1.RequestPasswordResetResponse, error) {
	if err := h.resets.Request(ctx, req.GetIdentifier()); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.RequestPasswordResetResponse{}, nil
}

func (h *AuthHandler) ResetPassword(ctx context.Context, req *identityv1.ResetPasswordRequest) (*identityv1.ResetPasswordResponse, error) {
	if err := h.svc.ResetPassword(ctx, req.GetToken(), req.GetNewPassword()); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.ResetPasswordResponse{Success: true}, nil
}

func (h *AuthHandler) BecomeSeller(ctx context.Context, req *identityv1.BecomeSellerRequest) (*identityv1.BecomeSellerResponse, error) {
	if _, err := auth.RequireUser(ctx); err != nil {
		return nil, err
	}
	sid := callerSID(ctx)
	if sid == "" {
		return nil, status.Error(codes.Unauthenticated, "session required")
	}
	res, err := h.svc.BecomeSeller(ctx, sid, req.GetTermsVersion())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrSessionNotFound):
			return nil, status.Error(codes.Unauthenticated, "session not found")
		case errors.Is(err, store.ErrNotActive):
			return nil, status.Error(codes.PermissionDenied, "account not active")
		case errors.Is(err, store.ErrRoleNotEligible):
			return nil, status.Error(codes.PermissionDenied, "role cannot become seller")
		}
		if errors.Is(err, auditx.ErrUnavailable) {
			st := status.New(codes.Unavailable, status.Convert(err).Message())
			if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Domain: "identity.platform", Reason: "AUDIT_UNAVAILABLE"}); derr == nil {
				return nil, withInfo.Err()
			}
		}
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.BecomeSellerResponse{Result: toResult(res)}, nil
}

func toResult(r identity.AuthResult) *identityv1.AuthResult {
	var refreshExp *timestamppb.Timestamp
	if !r.RefreshExpiresAt.IsZero() {
		refreshExp = timestamppb.New(r.RefreshExpiresAt)
	}
	return &identityv1.AuthResult{
		Token:            r.Token,
		RefreshToken:     r.RefreshToken,
		RefreshExpiresAt: refreshExp,
		DisplayName:      r.DisplayName,
		Principal: &commonv1.Principal{
			Id:     r.UserID,
			Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
			Scopes: r.Scopes,
		},
		MustChangePassword: r.MustChangePassword,
	}
}

func (h *AuthHandler) denyForcedChange(ctx context.Context, fullMethod string) error {
	if fullMethod == changePasswordMethod {
		return nil
	}
	p, ok := auth.FromContext(ctx)
	if !ok || p.Type != auth.TypeUser || len(p.Scopes) != 0 {
		return nil
	}
	me, err := h.svc.GetMyAccount(ctx, p.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return statusErr(ctx, h.logger, err)
	}
	if me.MustChangePassword {
		return status.Error(codes.PermissionDenied, "password change required")
	}
	return nil
}
