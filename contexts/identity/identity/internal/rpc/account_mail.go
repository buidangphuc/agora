package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const (
	scopeIdentityMail = "identity.mail"
	mailIssuerID      = "service-notification"
)

type AccountMailHandler struct {
	identityv1.UnimplementedAccountMailServiceServer

	svc    *identity.AuthService
	logger *slog.Logger
}

func NewAccountMailHandler(svc *identity.AuthService, logger *slog.Logger) *AccountMailHandler {
	return &AccountMailHandler{svc: svc, logger: orDefault(logger)}
}

func (h *AccountMailHandler) IssueAccountMail(ctx context.Context, req *identityv1.IssueAccountMailRequest) (*identityv1.IssueAccountMailResponse, error) {
	p, err := auth.RequireService(ctx, scopeIdentityMail)
	if err != nil {
		return nil, err
	}
	if p.ID != mailIssuerID {
		return nil, status.Error(codes.PermissionDenied, "identity.mail is held only by service-notification")
	}
	if req.GetMailId() == "" {
		return nil, status.Error(codes.InvalidArgument, "mail_id is required")
	}
	mail, err := h.svc.IssueAccountMail(ctx, req.GetMailId())
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.IssueAccountMailResponse{
		Purpose:   mail.Purpose,
		UserId:    mail.UserID,
		ToAddress: mail.To,
		Token:     mail.Token,
		ExpiresAt: timestamppb.New(mail.ExpiresAt),
	}, nil
}

func (h *AuthHandler) SetMyEmail(ctx context.Context, req *identityv1.SetMyEmailRequest) (*identityv1.SetMyEmailResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	pending, err := h.svc.SetMyEmail(ctx, p.ID, req.GetEmail(), req.GetCurrentPassword())
	if err != nil {
		return nil, h.fieldErr(ctx, err)
	}
	return &identityv1.SetMyEmailResponse{PendingEmail: pending}, nil
}

func (h *AuthHandler) ResendEmailVerification(ctx context.Context, _ *identityv1.ResendEmailVerificationRequest) (*identityv1.ResendEmailVerificationResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ResendEmailVerification(ctx, p.ID); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.ResendEmailVerificationResponse{}, nil
}

func (h *AuthHandler) ConfirmEmail(ctx context.Context, req *identityv1.ConfirmEmailRequest) (*identityv1.ConfirmEmailResponse, error) {
	if err := h.svc.ConfirmEmail(ctx, req.GetToken()); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.ConfirmEmailResponse{}, nil
}

func (h *AuthHandler) fieldErr(ctx context.Context, err error) error {
	var fe *identity.FieldError
	if errors.As(err, &fe) {
		return status.Error(codes.InvalidArgument, fe.Error())
	}
	return statusErr(ctx, h.logger, err)
}
