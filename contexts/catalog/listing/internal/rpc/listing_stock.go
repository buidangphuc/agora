package rpc

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

// ReserveStock atomically decrements inventory if sufficient stock is available.
func (h *ListingHandler) ReserveStock(
	ctx context.Context,
	req *listingv1.ReserveStockRequest,
) (*listingv1.ReserveStockResponse, error) {
	// Internal inventory mutation: only the order service (service principal with
	// listing.write) may call it; end users are denied even if forwarded.
	if _, err := auth.RequireService(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetReservationId() == "" {
		return nil, status.Error(codes.InvalidArgument, "reservation_id is required")
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if req.GetQuantity() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "quantity must be > 0")
	}
	// Idempotent on the caller-supplied reservation_id: a retried checkout with
	// the id of an active or committed reservation is a no-op, so stock is
	// decremented exactly once. There is no reserve without an id, so every
	// decrement leaves a reservation that can be committed, released and swept.
	if err := h.svc.ReserveStockIdempotent(ctx, req.GetReservationId(), req.GetListingId(), req.GetVariantId(), req.GetQuantity()); err != nil {
		if errors.Is(err, store.ErrOutOfStock) {
			return &listingv1.ReserveStockResponse{
				Success: false,
				Message: "insufficient stock",
			}, nil
		}
		if errors.Is(err, store.ErrReservationReleased) {
			return nil, status.Error(codes.FailedPrecondition, "reservation already released; reserve with a new reservation_id")
		}
		return nil, fail(ctx, err)
	}
	return &listingv1.ReserveStockResponse{Success: true}, nil
}

// ReleaseStock releases a reservation by reservation_id, restoring the quantity
// stored on it exactly once. listing_id, variant_id and quantity are ignored
// (kept on the wire for compatibility). A repeated, already swept or unknown id
// is a successful no-op; an empty id is INVALID_ARGUMENT.
func (h *ListingHandler) ReleaseStock(
	ctx context.Context,
	req *listingv1.ReleaseStockRequest,
) (*listingv1.ReleaseStockResponse, error) {
	// Internal inventory mutation: only the order service (service principal with
	// listing.write) may call it; end users are denied even if forwarded.
	if _, err := auth.RequireService(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetReservationId() == "" {
		return nil, status.Error(codes.InvalidArgument, "reservation_id is required")
	}
	if err := h.svc.ReleaseStock(ctx, req.GetReservationId()); err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.ReleaseStockResponse{Success: true}, nil
}

// CommitReservation makes an active reservation permanent (the order service calls it
// for every reservation of a checkout before placing the orders). Idempotent on
// reservation_id: OK for active or already committed; FAILED_PRECONDITION when
// the reservation was released (the order must not be placed); NOT_FOUND for an
// unknown id; INVALID_ARGUMENT for an empty id.
func (h *ListingHandler) CommitReservation(
	ctx context.Context,
	req *listingv1.CommitReservationRequest,
) (*listingv1.CommitReservationResponse, error) {
	// Internal inventory mutation: same authority as ReserveStock/ReleaseStock.
	if _, err := auth.RequireService(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetReservationId() == "" {
		return nil, status.Error(codes.InvalidArgument, "reservation_id is required")
	}
	if err := h.svc.CommitReservation(ctx, req.GetReservationId()); err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.CommitReservationResponse{}, nil
}

const maxReservationIDs = 200

var reservationStatuses = map[string]listingv1.ReservationStatus{
	"active":    listingv1.ReservationStatus_RESERVATION_STATUS_ACTIVE,
	"committed": listingv1.ReservationStatus_RESERVATION_STATUS_COMMITTED,
	"released":  listingv1.ReservationStatus_RESERVATION_STATUS_RELEASED,
}

func (h *ListingHandler) BatchGetReservations(
	ctx context.Context,
	req *listingv1.BatchGetReservationsRequest,
) (*listingv1.BatchGetReservationsResponse, error) {
	if _, err := auth.RequireService(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if n := len(req.GetReservationIds()); n == 0 || n > maxReservationIDs {
		return nil, status.Error(codes.InvalidArgument, "reservation_ids must name 1 to 200 reservations")
	}
	states, err := h.svc.ReservationStates(ctx, req.GetReservationIds())
	if err != nil {
		return nil, fail(ctx, err)
	}
	resp := &listingv1.BatchGetReservationsResponse{}
	for _, s := range states {
		resp.Reservations = append(resp.Reservations, &listingv1.ReservationState{
			ReservationId: s.ID, Status: reservationStatuses[s.Status], Quantity: s.Quantity,
		})
	}
	return resp, nil
}

// NewStockEventBuilder returns the store.StockEventBuilder that turns a
// stock snapshot into a ListingStockChanged outbox row. The repository calls it
// INSIDE the reserve / release / sweep transaction, so the row commits (or rolls
// back) with the stock change. The principal and request id come from the
// request context when present (the TTL sweep has neither).
func NewStockEventBuilder() store.StockEventBuilder {
	return func(ctx context.Context, snap store.StockSnapshot) (store.OutboxRow, error) {
		principal := principalProto(ctx)
		requestID := reqctx.RequestID(ctx)
		change := &listingv1.ListingStockChanged{
			ListingId: snap.ListingID,
			Stock:     snap.Stock,
			Variants:  toWire(store.Listing{Variants: snap.Variants}).GetVariants(),
		}
		eventID := uuid.NewString()
		payload, err := events.BuildListingStockChangedEnvelope(eventID, change, principal, requestID)
		if err != nil {
			return store.OutboxRow{}, err
		}
		return store.OutboxRow{
			EventID:       eventID,
			AggregateType: "Listing",
			AggregateID:   snap.ListingID,
			EventType:     events.ListingStockChangedEventType,
			Payload:       payload,
			RequestID:     requestID,
		}, nil
	}
}
