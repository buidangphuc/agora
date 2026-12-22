package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auditx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	commonv1 "github.com/buidangphuc/team-identity/generated/platform/common/v1"
	identityv1 "github.com/buidangphuc/team-identity/generated/platform/identity/v1"
	"github.com/buidangphuc/team-identity/internal/identity"
	"github.com/buidangphuc/team-identity/internal/store"
)

const maxRefreshTokenLen = 256

type AuthHandler struct {
	identityv1.UnimplementedAuthServiceServer
	svc *identity.AuthService

	exposeResetToken bool
	logger           *slog.Logger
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

func (h *AuthHandler) WithExposeResetToken(on bool) *AuthHandler {
	h.exposeResetToken = on
	return h
}

func (h *AuthHandler) Register(ctx context.Context, req *identityv1.RegisterRequest) (*identityv1.RegisterResponse, error) {
	res, err := h.svc.RegisterWithConsent(withClient(ctx), req.GetUsername(), req.GetPassword(), req.GetRole(), req.GetReferralCode(), req.GetTermsVersion(), req.GetPrivacyVersion())
	if err != nil {
		var fe *identity.FieldError
		if errors.As(err, &fe) {
			return nil, status.Error(codes.InvalidArgument, fe.Error())
		}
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
	return &identityv1.GetMyAccountResponse{UserId: u.ID, CreatedAt: timestamppb.New(u.CreatedAt)}, nil
}

func (h *AuthHandler) Login(ctx context.Context, req *identityv1.LoginRequest) (*identityv1.LoginResponse, error) {
	res, err := h.svc.Login(withClient(ctx), req.GetUsername(), req.GetPassword())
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
	iss, err := h.svc.IssuePasswordReset(ctx, req.GetUsername())
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	if iss.Token != "" {
		h.logger.InfoContext(ctx, "password_reset.issued",
			"expires_at", iss.ExpiresAt.Unix(),
			"token_fingerprint", identity.TokenFingerprint(iss.Token))
	}
	resp := &identityv1.RequestPasswordResetResponse{ExpiresAt: iss.ExpiresAt.Unix()}
	if h.exposeResetToken {
		resp.ResetToken = iss.Token
	}
	return resp, nil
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
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable && st.Message() == auditx.Message {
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
		Username:         r.Username,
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
