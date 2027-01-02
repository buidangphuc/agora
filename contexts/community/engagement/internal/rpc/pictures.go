package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func (h *Handler) CreatePictureUpload(
	ctx context.Context, req *engagementv1.CreatePictureUploadRequest,
) (*engagementv1.CreatePictureUploadResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	up, err := h.pictures.CreateUpload(ctx, userID(ctx), req.GetPurpose(), req.GetContentType(), req.GetSizeBytes())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.CreatePictureUploadResponse{UploadUrl: up.URL, Key: up.Key, ExpiresAt: timestamppb.New(up.ExpiresAt)}, nil
}

func (h *Handler) reviewMessage(r store.Review) *engagementv1.Review {
	wire := toWireReview(r)
	wire.MediaLinks = h.pictures.ReviewLinks(r)
	return wire
}

func (h *Handler) hiddenReviewMessage(ctx context.Context, r store.Review) (*engagementv1.Review, error) {
	links, err := h.pictures.HiddenReviewLinks(ctx, r)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wire := toWireReview(r)
	wire.MediaLinks = links
	return wire, nil
}

func (h *Handler) withEvidenceLinks(ctx context.Context, wire *engagementv1.Dispute) error {
	links, err := h.pictures.EvidenceLinks(ctx, wire.GetEvidenceUrls())
	if err != nil {
		return h.fail(ctx, err)
	}
	wire.EvidenceLinks = links
	return nil
}
