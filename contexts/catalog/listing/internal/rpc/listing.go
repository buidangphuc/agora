// Package rpc is the gRPC transport adapter: it implements the generated
// service server interface and maps between wire (protobuf) and domain types.
//
// This file depends on generated code and only compiles AFTER `make proto`.
package rpc

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

// ListingHandler implements listingv1.ListingServiceServer.
type ListingHandler struct {
	// Embedding Unimplemented keeps the server forward-compatible when new RPCs
	// are added to the proto before they're implemented here.
	listingv1.UnimplementedListingServiceServer

	svc        *listing.ListingService
	categories store.CategoryRepository
	brands     store.BrandRepository
	storage    objects.StorageClient
	featured   *listing.FeaturedService
	// bundles backs the Listing Bundle RPCs (F5). Optional: nil until wired via
	// WithBundles, in which case those RPCs report Unavailable.
	bundles *listing.BundleService
}

func (h *ListingHandler) WithBrands(b store.BrandRepository) *ListingHandler {
	h.brands = b
	return h
}

// WithBundles attaches the bundle service (F5) and returns the handler for
// chaining. Kept separate from NewListingHandler so the existing listing
// construction path (and its callers/tests) stay untouched.
func (h *ListingHandler) WithBundles(b *listing.BundleService) *ListingHandler {
	h.bundles = b
	return h
}

// NewListingHandler builds the handler around the business service, category
// repo, and storage client. The handler no longer publishes to Kafka on the
// request path (the classic dual-write hazard): it builds the EventEnvelope and
// hands it to the service, which records it in the same transaction as the
// listing write (the transactional outbox, ADR-0002). A background relayer
// publishes those rows — see internal/events/relayer.go.
func NewListingHandler(
	svc *listing.ListingService,
	categories store.CategoryRepository,
	store objects.StorageClient,
) *ListingHandler {
	return &ListingHandler{
		svc:        svc,
		categories: categories,
		storage:    store,
	}
}

// GetListing returns a single listing: enforce read scope, load, map domain->wire.
func (h *ListingHandler) GetListing(
	ctx context.Context,
	req *listingv1.GetListingRequest,
) (*listingv1.GetListingResponse, error) {
	// Coarse RBAC via the Principal the auth interceptor placed on the context.
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	l, err := h.svc.Get(ctx, req.GetId())
	if err != nil {
		return nil, fail(ctx, err)
	}

	// Non-published (draft, rejected) listings are visible only to the owner,
	// a moderator or an internal service; everyone else gets the same NOT_FOUND as an
	// unknown id so the response is not an existence oracle.
	if !canSee(ctx, l) {
		return nil, status.Error(codes.NotFound, "not_found")
	}

	return &listingv1.GetListingResponse{Listing: toWireFor(ctx, l)}, nil
}

// BatchGetListings reads up to 100 listings in one store call, with the scope and
// the visibility rules of GetListing. Descriptions are left out: they have no
// length limit, so a few huge ones could exceed the message size.
func (h *ListingHandler) BatchGetListings(
	ctx context.Context,
	req *listingv1.BatchGetListingsRequest,
) (*listingv1.BatchGetListingsResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	found, err := h.svc.GetMany(ctx, req.GetIds())
	if err != nil {
		return nil, fail(ctx, err)
	}
	wire := make([]*listingv1.Listing, 0, len(found))
	for _, l := range found {
		if !canSee(ctx, l) {
			continue
		}
		l.Description = ""
		wire = append(wire, toWireFor(ctx, l))
	}
	return &listingv1.BatchGetListingsResponse{Listings: wire}, nil
}

// ListListings returns a keyset page of listings, newest first.
func (h *ListingHandler) ListListings(
	ctx context.Context,
	req *listingv1.ListListingsRequest,
) (*listingv1.ListListingsResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}

	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}

	// An unspecified status means published. Any other status (draft, rejected) is a
	// moderation view: moderator or internal service only. A seller's own drafts
	// live on ListMyListings.
	st := store.StatusPublished
	if filter := req.GetStatusFilter(); filter != listingv1.ListingStatus_LISTING_STATUS_UNSPECIFIED {
		if st = store.ListingStatus(enumtext.Of(filter)); st == "" {
			return nil, status.Error(codes.InvalidArgument, "unknown status")
		}
	}
	if st != store.StatusPublished && !seesModeration(ctx) {
		return nil, status.Error(codes.PermissionDenied, "permission denied")
	}

	page, err := h.svc.List(ctx, cursor, pageSize, st)
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.ListListingsResponse{
		Listings: toWireList(page.Items),
		Page:     &commonv1.PageResponse{NextCursor: page.NextCursor, Total: page.Total},
	}, nil
}

const maxMyListingsQueryRunes = 100

// ListMyListings returns the caller's own listings (the seller center).
func (h *ListingHandler) ListMyListings(
	ctx context.Context,
	req *listingv1.ListMyListingsRequest,
) (*listingv1.ListMyListingsResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	ownerID := principalOwner(ctx)

	query := strings.TrimSpace(req.GetQuery())
	if utf8.RuneCountInString(query) > maxMyListingsQueryRunes {
		return nil, status.Error(codes.InvalidArgument, "query is too long")
	}
	var statuses []store.ListingStatus
	for _, st := range req.GetStatuses() {
		if st == listingv1.ListingStatus_LISTING_STATUS_UNSPECIFIED {
			return nil, status.Error(codes.InvalidArgument, "status must be specified")
		}
		name := store.ListingStatus(enumtext.Of(st))
		if name == "" {
			return nil, status.Error(codes.InvalidArgument, "unknown status")
		}
		statuses = append(statuses, name)
	}

	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}

	filter := store.ListingFilter{Statuses: statuses, Query: query}
	page, err := h.svc.ListMine(ctx, ownerID, filter, cursor, pageSize)
	if err != nil {
		return nil, fail(ctx, err)
	}
	mine := make([]*listingv1.Listing, 0, len(page.Items))
	for _, l := range page.Items {
		mine = append(mine, toWireFor(ctx, l))
	}
	return &listingv1.ListMyListingsResponse{
		Listings: mine,
		Page:     &commonv1.PageResponse{NextCursor: page.NextCursor, Total: page.Total},
	}, nil
}

// CreateListing stores a new listing (seller "đăng bán") and emits a
// ListingChanged(CREATED) event so read-models (the search service) can index it.
func (h *ListingHandler) CreateListing(
	ctx context.Context,
	req *listingv1.CreateListingRequest,
) (*listingv1.CreateListingResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetListing() == nil {
		return nil, status.Error(codes.InvalidArgument, "listing is required")
	}
	ownerID := principalOwner(ctx)
	created, err := h.svc.CreateWithEvent(ctx, fromWire(req.GetListing()), ownerID,
		h.enqueueListingChanged(ctx, listingv1.ChangeType_CHANGE_TYPE_CREATED))
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.CreateListingResponse{Listing: toWire(created)}, nil
}

// UpdateListing replaces an existing listing and emits ListingChanged(UPDATED).
func (h *ListingHandler) UpdateListing(
	ctx context.Context,
	req *listingv1.UpdateListingRequest,
) (*listingv1.UpdateListingResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetListing() == nil || req.GetListing().GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing.id is required")
	}
	ownerID := principalOwner(ctx)
	l := fromWire(req.GetListing())
	l.StockDelta = req.GetStockDelta()
	for _, d := range req.GetVariantStockDeltas() {
		l.VariantStockDeltas = append(l.VariantStockDeltas, store.VariantStockDelta{VariantID: d.GetVariantId(), Delta: d.GetDelta()})
	}
	updated, err := h.svc.UpdateWithEvent(ctx, l, ownerID,
		h.enqueueListingChanged(ctx, listingv1.ChangeType_CHANGE_TYPE_UPDATED))
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.UpdateListingResponse{Listing: toWire(updated)}, nil
}

// DeleteListing removes the caller's own listing and emits ListingChanged(DELETED).
func (h *ListingHandler) DeleteListing(
	ctx context.Context,
	req *listingv1.DeleteListingRequest,
) (*listingv1.DeleteListingResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	ownerID := principalOwner(ctx)
	_, err := h.svc.DeleteWithEvent(ctx, req.GetId(), ownerID,
		h.enqueueListingChanged(ctx, listingv1.ChangeType_CHANGE_TYPE_DELETED))
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.DeleteListingResponse{}, nil
}

// GetImageUploadUrl returns a presigned S3 PUT URL for uploading a product image.
func (h *ListingHandler) GetImageUploadUrl( //nolint:revive
	ctx context.Context,
	req *listingv1.GetImageUploadUrlRequest,
) (*listingv1.GetImageUploadUrlResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if h.storage == nil {
		return nil, status.Error(codes.Unavailable, "storage service unavailable")
	}
	uploadURL, imageKey, publicURL, err := h.storage.GetPresignedUploadURL(
		ctx,
		req.GetContentType(),
		req.GetFilename(),
		req.GetSizeBytes(),
	)
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.GetImageUploadUrlResponse{
		UploadUrl: uploadURL,
		ImageKey:  imageKey,
		PublicUrl: publicURL,
	}, nil
}

// ListCategories returns product categories, optionally filtered by parent_id.
func (h *ListingHandler) ListCategories(
	ctx context.Context,
	req *listingv1.ListCategoriesRequest,
) (*listingv1.ListCategoriesResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	if h.categories == nil {
		return &listingv1.ListCategoriesResponse{}, nil
	}
	items, err := h.categories.List(ctx, req.GetParentId())
	if err != nil {
		return nil, fail(ctx, err)
	}
	wire := make([]*listingv1.Category, 0, len(items))
	for _, c := range items {
		wire = append(wire, &listingv1.Category{
			Id:           c.ID,
			Name:         c.Name,
			Slug:         c.Slug,
			ParentId:     c.ParentID,
			DisplayOrder: c.DisplayOrder,
			IconUrl:      c.IconURL,
		})
	}
	return &listingv1.ListCategoriesResponse{Categories: wire}, nil
}

func (h *ListingHandler) ListBrands(
	ctx context.Context,
	_ *listingv1.ListBrandsRequest,
) (*listingv1.ListBrandsResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	if h.brands == nil {
		return &listingv1.ListBrandsResponse{}, nil
	}
	items, err := h.brands.List(ctx)
	if err != nil {
		return nil, fail(ctx, err)
	}
	wire := make([]*listingv1.Brand, 0, len(items))
	for _, b := range items {
		wire = append(wire, &listingv1.Brand{Code: b.Code, Name: b.Name})
	}
	return &listingv1.ListBrandsResponse{Brands: wire}, nil
}

// GetCategory returns a single category by id.
func (h *ListingHandler) GetCategory(
	ctx context.Context,
	req *listingv1.GetCategoryRequest,
) (*listingv1.GetCategoryResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if h.categories == nil {
		return nil, status.Error(codes.NotFound, "category not found")
	}
	c, err := h.categories.Get(ctx, req.GetId())
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.GetCategoryResponse{
		Category: &listingv1.Category{
			Id:           c.ID,
			Name:         c.Name,
			Slug:         c.Slug,
			ParentId:     c.ParentID,
			DisplayOrder: c.DisplayOrder,
			IconUrl:      c.IconURL,
		},
	}, nil
}

// enqueueListingChanged returns the EnqueueFn the service invokes inside the
// write transaction. It captures the acting principal and request id from the
// context now (request-scoped), and — given the just-persisted listing — builds
// the ListingChanged EventEnvelope with a fresh event_id that becomes the outbox
// row's primary key (a stable dedupe id under at-least-once). No Kafka produce
// happens here: the row is written in the same tx as the listing, and the
// relayer publishes it later.
func (h *ListingHandler) enqueueListingChanged(ctx context.Context, change listingv1.ChangeType) store.EnqueueFn {
	principal := principalProto(ctx)
	requestID := reqctx.RequestID(ctx)
	return func(written store.Listing) (store.OutboxRow, error) {
		wire := toWire(written)
		wire.Moderation = moderationWire(written, false, false)
		wire.ShipFromProvince = identityv1.Province_PROVINCE_UNSPECIFIED
		eventID := uuid.NewString()
		payload, err := events.BuildListingChangedEnvelope(eventID, wire, change, principal, requestID)
		if err != nil {
			return store.OutboxRow{}, err
		}
		return store.OutboxRow{
			EventID:       eventID,
			AggregateType: "Listing",
			AggregateID:   written.ID,
			EventType:     events.ListingChangedEventType,
			Payload:       payload,
			RequestID:     requestID,
		}, nil
	}
}

func principalProto(ctx context.Context) *commonv1.Principal {
	p, ok := auth.FromContext(ctx)
	if !ok {
		return nil
	}
	t := commonv1.PrincipalType_PRINCIPAL_TYPE_UNSPECIFIED
	switch p.Type {
	case auth.TypeUser:
		t = commonv1.PrincipalType_PRINCIPAL_TYPE_USER
	case auth.TypeService:
		t = commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE
	case auth.TypeAnonymous:
		t = commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS
	}
	return &commonv1.Principal{Id: p.ID, Type: t, Scopes: p.Scopes}
}

// isService reports whether the caller is an internal service principal
// (type SERVICE) holding listing.read. The type check matters: a user principal
// carrying the same scopes gets no extra access.
func isService(ctx context.Context) bool {
	p, ok := auth.FromContext(ctx)
	return ok && p.Type == auth.TypeService && p.HasScope("listing.read")
}

// canSee is the read rule for one listing.
func canSee(ctx context.Context, l store.Listing) bool {
	return l.Status == store.StatusPublished || canSeeNonPublished(ctx, l.SellerID)
}

// canSeeNonPublished is the read rule for draft/rejected listings.
func canSeeNonPublished(ctx context.Context, sellerID string) bool {
	if seesModeration(ctx) {
		return true
	}
	id := principalOwner(ctx)
	return id != "" && id == sellerID
}

// seesModeration reports whether the caller is a user holding moderation.view or
// an internal service.
func seesModeration(ctx context.Context) bool {
	p, ok := auth.FromContext(ctx)
	moderator := ok && p.Type == auth.TypeUser && p.HasScope(staffperm.ModerationView)
	return moderator || isService(ctx)
}

// principalOwner is the id of the context Principal.
func principalOwner(ctx context.Context) string {
	p, ok := auth.FromContext(ctx)
	if !ok {
		return ""
	}
	return p.ID
}
