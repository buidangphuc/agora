package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

type SharingHandler struct {
	sharingv1.UnimplementedSharingServiceServer
	svc    *sharelink.Service
	logger *slog.Logger
	errs   grpcx.ErrorTable
}

func NewSharingHandler(svc *sharelink.Service, logger *slog.Logger) (*SharingHandler, error) {
	if svc == nil {
		return nil, errors.New("rpc: share link service is required")
	}
	if logger == nil {
		return nil, errors.New("rpc: logger is required")
	}
	errs, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: sharelink.ErrEmptyTargetType, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrEmptyTargetID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrEmptyShortCode, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrInvalidTargetType, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrTargetIDTooLong, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrInvalidUTM, Code: codes.InvalidArgument},
		grpcx.Rule{Target: sharelink.ErrShareLinkNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: sharelink.ErrInviteLink, Code: codes.FailedPrecondition, Reason: "INVITE_LINK_NOT_DELETABLE", Domain: reasonDomain},
		grpcx.Rule{Target: sharelink.ErrUserErased, Code: codes.NotFound, Message: "user not found"},
	)
	if err != nil {
		return nil, err
	}
	return &SharingHandler{svc: svc, logger: logger, errs: errs}, nil
}

func RegisterSharing(srv *grpc.Server, h *SharingHandler) {
	sharingv1.RegisterSharingServiceServer(srv, h)
}

func (h *SharingHandler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

func creatorID(ctx context.Context) string {
	p, ok := auth.FromContext(ctx)
	if !ok || p.Anonymous() {
		return ""
	}
	return p.ID
}

func (h *SharingHandler) CreateShareLink(ctx context.Context, req *sharingv1.CreateShareLinkRequest) (*sharingv1.CreateShareLinkResponse, error) {
	target := enumtext.Of(req.GetTargetKind())
	if target == "" && req.GetTargetKind() != sharingv1.ShareTargetType_SHARE_TARGET_TYPE_UNSPECIFIED {
		return nil, h.fail(ctx, sharelink.ErrInvalidTargetType)
	}
	link, err := h.svc.CreateShareLink(ctx, creatorID(ctx), target, req.GetTargetId(), req.GetUtm())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &sharingv1.CreateShareLinkResponse{ShortCode: link.ShortCode}, nil
}

func (h *SharingHandler) ResolveShareLink(ctx context.Context, req *sharingv1.ResolveShareLinkRequest) (*sharingv1.ResolveShareLinkResponse, error) {
	link, err := h.svc.ResolveShareLink(ctx, req.GetShortCode())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	kind, _ := enumtext.Parse[sharingv1.ShareTargetType](link.TargetType)
	return &sharingv1.ResolveShareLinkResponse{
		TargetKind: kind,
		TargetId:   link.TargetID,
		Utm:        link.UTM,
		OgMeta: &sharingv1.OgMeta{
			Title:       link.OgTitle,
			Description: link.OgDescription,
			ImageUrl:    link.OgImageURL,
		},
		ClickCount: link.ClickCount,
	}, nil
}
