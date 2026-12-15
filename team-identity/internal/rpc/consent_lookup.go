package rpc

import (
	"context"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	identityv1 "github.com/buidangphuc/team-identity/generated/platform/identity/v1"
)

const (
	scopeConsentRead     = "consent.read"
	consentReaderID      = "service-team-eval"
	consentPurposePrefix = "CONSENT_PURPOSE_"
)

type ConsentReader interface {
	LatestConsentGranted(ctx context.Context, userID, purpose string) (bool, error)
}

type ConsentLookupHandler struct {
	identityv1.UnimplementedConsentLookupServiceServer

	consents ConsentReader
	logger   *slog.Logger
}

func NewConsentLookupHandler(consents ConsentReader, logger *slog.Logger) *ConsentLookupHandler {
	return &ConsentLookupHandler{consents: consents, logger: orDefault(logger)}
}

func (h *ConsentLookupHandler) GetUserConsent(ctx context.Context, req *identityv1.GetUserConsentRequest) (*identityv1.GetUserConsentResponse, error) {
	p, err := auth.RequireService(ctx, scopeConsentRead)
	if err != nil {
		return nil, err
	}
	if p.ID != consentReaderID {
		return nil, status.Error(codes.PermissionDenied, "consent.read is held only by service-team-eval")
	}
	if req.GetPurpose() == identityv1.ConsentPurpose_CONSENT_PURPOSE_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "purpose is required")
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	purpose := strings.TrimPrefix(req.GetPurpose().String(), consentPurposePrefix)
	granted, err := h.consents.LatestConsentGranted(ctx, req.GetUserId(), purpose)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.GetUserConsentResponse{Granted: granted}, nil
}
