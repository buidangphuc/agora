// Package store is the persistence boundary. It exposes domain types and a
// port; the concrete store is swappable (Postgres in production, an in-memory
// fake for tests). Nothing above this package imports a DB driver directly.
package store

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned by Get/Update/Delete when the row is absent.
var (
	ErrNotFound        = errors.New("listing not found")
	ErrOutOfStock      = errors.New("insufficient stock")
	ErrVariantNotFound = errors.New("variant not found")

	// ErrReservationNotFound: the reservation_id is unknown (CommitReservation).
	ErrReservationNotFound = errors.New("reservation not found")
	// ErrReservationReleased: the reservation was already released (its stock
	// was given back). CommitReservation and a re-reserve under the same id fail
	// with it instead of reporting a false success.
	ErrReservationReleased = errors.New("reservation already released")
	// ErrReservationMismatch: a reserve repeated an existing reservation_id with
	// a different listing, variant or quantity. A retry must be identical.
	ErrReservationMismatch = errors.New("reservation id reused with different listing, variant or quantity")
	// ErrReservationIDRequired: ReserveStockIdempotent was called without a
	// reservation id. There is no ledger-less reserve path.
	ErrReservationIDRequired   = errors.New("reservation id required")
	ErrReservationNotCommitted = errors.New("reservation is not committed")
	ErrReturnKeyTaken          = errors.New("return key already used")
	ErrReturnAboveReservation  = errors.New("return above the reservation")
	// ErrListingNotReservable: a new reservation targeted a listing that is not published.
	ErrListingNotReservable = errors.New("listing not reservable")

	ErrStockBelowZero  = errors.New("stock cannot go below zero")
	ErrStockOverflow   = errors.New("stock exceeds the maximum")
	ErrVariantInvalid  = errors.New("variant id does not belong to the listing")
	ErrVariantReserved = errors.New("variant has an active reservation")

	ErrSKUTaken = errors.New("the seller already uses this sku")

	ErrCategoryUnknown = errors.New("the category does not exist")

	// ErrListingCapReached: the seller is at or over the plan listing cap.
	ErrListingCapReached = errors.New("seller listing cap reached")
)

// Reservation lifecycle (owned by the listing service): active -> committed | released,
// and committed -> released. Only an active reservation expires (TTL sweep);
// stock is restored once, when a reservation becomes released.
const (
	ReservationActive    = "active"
	ReservationCommitted = "committed"
	ReservationReleased  = "released"
)

// Page sizing: a page request of 0 uses the default; anything above the max is
// clamped so a caller can't ask for an unbounded scan.
const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// Variant represents a specific SKU/option of a product.
type Variant struct {
	ID        string
	ListingID string
	Name      string
	SKU       string
	Price     int64
	Stock     int32
	ImageURL  string
	Options   []VariantOption
}

type VariantOption struct {
	Group      string `json:"group"`
	Value      string `json:"value,omitempty"`
	CustomText string `json:"custom_text,omitempty"`
}

type VariantStockDelta struct {
	VariantID string
	Delta     int32
}

// Listing is the persistence-layer domain value. It is intentionally decoupled
// from the generated protobuf Listing: the handler maps between wire and domain
// so the contract and the storage model can evolve independently.
type Listing struct {
	ID            string
	Title         string
	Description   string
	Price         int64  // minor units (e.g. VND), integer to avoid float money
	Currency      string // ISO 4217
	Status        ListingStatus
	SellerID      string // owner Principal id (server-assigned on create)
	ShopID        string
	ShipFrom      string
	ImageKeys     []string // storage keys in object store
	CategoryID    string   // category ID
	Stock         int32    // base stock if no variants
	BrandCode     string
	BrandOther    string
	OriginCountry string
	WeightGrams   int32
	Variants      []Variant // product variants

	StockDelta         int32
	VariantStockDeltas []VariantStockDelta

	// Moderation state.
	ModerationReasonCode string
	ModerationNote       string
	ScreenFlags          []ScreenFlag
	ModerationDecidedAt  time.Time
	SubmittedAt          time.Time

	// CreatedAt is set by the store on create.
	CreatedAt time.Time

	// Optimistic-concurrency fields. UpdatedAt is filled by
	// Get/scan from listings.updated_at. For UpdateTx, LoadedStatus and
	// LoadedUpdatedAt are the status/updated_at the caller read before deciding;
	// when LoadedUpdatedAt is non-zero the write is conditional on both.
	UpdatedAt       time.Time
	LoadedStatus    ListingStatus
	RequireSelling  bool
	LoadedUpdatedAt time.Time
}

// ErrStatusChanged: a conditional write (UpdateTx with LoadedUpdatedAt, or
// ModerateTx) found the row's status/updated_at no longer what the caller read.
var ErrStatusChanged = errors.New("listing changed, reload and retry")

// ModerationUpdate is the admin decision persisted by ModerateTx.
type ModerationUpdate struct {
	ToStatus   ListingStatus
	ReasonCode string
	Note       string
	DecidedAt  time.Time
}

// Page is a single page of listings plus keyset-pagination metadata.
type Page struct {
	Items      []Listing
	NextCursor string // empty => no further pages
	Total      int64  // total rows matching the query (-1 => unknown)
}

// ListingRepository is the port the service depends on. Cursor is an opaque
// keyset of the last row of the previous page; empty means "from the start".
type ListingRepository interface {
	Get(ctx context.Context, id string) (Listing, error)
	// GetByIDs reads many listings (variants included) in one batch. Unknown
	// ids are omitted from the result without error.
	GetByIDs(ctx context.Context, ids []string) (map[string]Listing, error)
	// List returns a page filtered by status (empty status = all), newest first.
	// ErrInvalidCursor for a cursor that List did not issue.
	List(ctx context.Context, cursor string, pageSize int32, status ListingStatus) (Page, error)
	// ListByOwner returns a page of listings owned by ownerID.
	ListByOwner(ctx context.Context, ownerID string, filter ListingFilter, cursor string, pageSize int32) (Page, error)
	// Create inserts a new listing (id must be set by the caller).
	Create(ctx context.Context, l Listing) (Listing, error)
	// CountBySeller counts every listing of the seller, any status.
	CountBySeller(ctx context.Context, sellerID string) (int64, error)
	// CreateCapped counts the seller's listings and inserts under a per-seller lock;
	// ErrListingCapReached when count >= limit (limit -1 = unlimited).
	CreateCapped(ctx context.Context, l Listing, limit int64) (Listing, error)
	// Update replaces the listing identified by l.ID; ErrNotFound if absent.
	Update(ctx context.Context, l Listing) (Listing, error)
	// Delete removes the listing by id, returning the deleted row (for the
	// event); ErrNotFound if absent.
	Delete(ctx context.Context, id string) (Listing, error)
	// ReserveStockIdempotent decrements inventory keyed on a stable reservationID:
	// a repeat call with the id of an active or committed reservation is a no-op
	// returning nil, so a retried checkout never double-decrements; a repeat with
	// the id of a RELEASED reservation returns ErrReservationReleased (its stock
	// was given back, the caller must use a new id). The reservation is recorded
	// with the given expiresAt. reservationID is required
	// (ErrReservationIDRequired): there is no ledger-less decrement, so every
	// decrement can be committed, released and swept.
	ReserveStockIdempotent(ctx context.Context, reservationID, listingID, variantID string, quantity int32, expiresAt time.Time) error
	// SweepExpiredReservations releases every still-active reservation whose
	// expires_at is at or before now, restoring the reserved stock, and returns how
	// many were released (AD3 domain side). Idempotent and safe to re-run.
	SweepExpiredReservations(ctx context.Context, now time.Time) (int, error)
	// CommitReservation moves an active reservation to committed so the TTL
	// sweeper never restores it. Idempotent: an already committed reservation is
	// a no-op success. ErrReservationReleased if it was released;
	// ErrReservationNotFound if the id is unknown.
	CommitReservation(ctx context.Context, reservationID string) error
	// ReservationStates reads the named reservations, ordered by id. Unknown ids
	// are omitted.
	ReservationStates(ctx context.Context, ids []string) ([]ReservationState, error)
	ReturnStock(ctx context.Context, key string, items []ReturnedUnits) error
	// ReleaseReservation releases a reservation by id: if it is active or
	// committed it moves to released and the quantity STORED on the reservation
	// is restored, exactly once, in the same transaction. A repeat, or a
	// reservation the sweep already released, is ReleaseNoOp; an id that was
	// never reserved is ReleaseUnknown (also a no-op, reported separately so the
	// caller can log it). The caller-supplied quantity is never used.
	ReleaseReservation(ctx context.Context, reservationID string) (ReleaseOutcome, error)
}

// ReleaseOutcome reports what ReleaseReservation did.
type ReleaseOutcome int

const (
	// ReleaseApplied: the reservation moved to released and stock was restored.
	ReleaseApplied ReleaseOutcome = iota
	// ReleaseNoOp: the reservation was already released (or swept); nothing changed.
	ReleaseNoOp
	// ReleaseUnknown: no reservation with that id exists; nothing changed.
	ReleaseUnknown
)

type SKUTakenError struct{ SKU string }

func (e *SKUTakenError) Error() string { return ErrSKUTaken.Error() }

func (e *SKUTakenError) Unwrap() error { return ErrSKUTaken }
