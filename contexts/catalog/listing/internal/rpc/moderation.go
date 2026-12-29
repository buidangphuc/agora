package rpc

import (
	"context"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const maxModerationNoteChars = 500

func adminMayGive(reason listingv1.ModerationReason) bool {
	switch reason {
	case listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT, listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE:
		return false
	}
	return enumtext.Of(reason) != ""
}

func decisionFromWire(d listingv1.ModerationDecision) (listing.ModerationDecision, bool) {
	switch d {
	case listingv1.ModerationDecision_MODERATION_DECISION_APPROVE:
		return listing.DecisionApprove, true
	case listingv1.ModerationDecision_MODERATION_DECISION_REJECT:
		return listing.DecisionReject, true
	case listingv1.ModerationDecision_MODERATION_DECISION_BAN:
		return listing.DecisionBan, true
	}
	return "", false
}

func requireStaff(ctx context.Context, permission string) error {
	if _, err := auth.RequireUser(ctx); err != nil {
		return err
	}
	_, err := auth.RequireScopes(ctx, permission)
	return err
}

// ModerateListing applies a moderation decision (moderation.decide, audited first).
func (h *ListingHandler) ModerateListing(ctx context.Context, req *listingv1.ModerateListingRequest) (*listingv1.ModerateListingResponse, error) {
	if err := requireStaff(ctx, staffperm.ModerationDecide); err != nil {
		return nil, err
	}
	dec, ok := decisionFromWire(req.GetDecision())
	switch {
	case req.GetListingId() == "":
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	case !ok:
		return nil, status.Error(codes.InvalidArgument, "decision is required")
	case dec != listing.DecisionApprove && req.GetReason() == listingv1.ModerationReason_MODERATION_REASON_UNSPECIFIED:
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	case req.GetReason() != listingv1.ModerationReason_MODERATION_REASON_UNSPECIFIED && !adminMayGive(req.GetReason()):
		return nil, status.Error(codes.InvalidArgument, "reason is unknown or reserved for the server")
	case utf8.RuneCountInString(req.GetNote()) > maxModerationNoteChars:
		return nil, status.Error(codes.InvalidArgument, "note exceeds 500 characters")
	}
	actor := principalOwner(ctx)
	l, err := h.svc.ModerateListing(ctx, listing.ModerateInput{
		ListingID: req.GetListingId(), Decision: dec, ReasonCode: enumtext.Of(req.GetReason()), Note: req.GetNote(),
	}, actor, h.enqueueListingChanged(ctx, listingv1.ChangeType_CHANGE_TYPE_UPDATED))
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.ModerateListingResponse{Listing: toWireFor(ctx, l)}, nil
}

// ListModerationQueue lists pending_review listings, oldest first (moderation.view, not audited).
func (h *ListingHandler) ListModerationQueue(ctx context.Context, req *listingv1.ListModerationQueueRequest) (*listingv1.ListModerationQueueResponse, error) {
	if err := requireStaff(ctx, staffperm.ModerationView); err != nil {
		return nil, err
	}
	var cursor string
	var size int32
	if p := req.GetPage(); p != nil {
		cursor, size = p.GetCursor(), p.GetPageSize()
	}
	page, err := h.svc.ListModerationQueue(ctx, cursor, size)
	if err != nil {
		return nil, fail(ctx, err)
	}
	items := make([]*listingv1.ModerationQueueItem, 0, len(page.Items))
	for _, l := range page.Items {
		it := &listingv1.ModerationQueueItem{Listing: toWireFor(ctx, l)}
		if !l.SubmittedAt.IsZero() {
			it.SubmittedAt = timestamppb.New(l.SubmittedAt)
		}
		items = append(items, it)
	}
	return &listingv1.ListModerationQueueResponse{
		Items: items,
		Page:  &commonv1.PageResponse{NextCursor: page.NextCursor, Total: page.Total},
	}, nil
}
