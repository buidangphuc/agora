// Package listing holds business logic, independent of gRPC and of storage. It
// depends on the repository port and returns domain values; the handler
// (internal/handler) adapts these to the generated protobuf types.
package listing

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/screen"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	aiv1 "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// ErrStatusLocked: the listing is BANNED or HELD; seller writes and deletes are
// refused. The handler maps it to codes.FailedPrecondition.
var ErrStatusLocked = errors.New("listing status is locked")

// KeywordMatcher is the local prohibited-term screen (*screen.Screener satisfies it).
type KeywordMatcher interface {
	Match(text string) []string
}

// Screener is the AI screen (*screen.AIClient satisfies it).
type Screener interface {
	ScreenListing(ctx context.Context, in screen.ScreenInput) (*aiv1.ScreenListingResponse, error)
}

var (
	ErrTitleInvalid        = errors.New("title must be 1 to 200 characters")
	ErrDescriptionTooLong  = errors.New("description must be at most 5000 characters")
	ErrCurrencyUnsupported = errors.New("currency must be VND")
	ErrSKUInvalid          = errors.New("sku must be 1 to 64 letters, digits, dots, dashes or underscores")
	ErrVariantImageInvalid = errors.New("variant image must be a key of the upload service")
	ErrPriceInvalid        = errors.New("price must be between 1 and 1000000000000")
	ErrStockInvalid        = errors.New("stock must not be negative")
	ErrVariantPriceInvalid = errors.New("variant price must be between 0 and 1000000000000")
)

const (
	MaxTitleRunes       = 200
	MaxDescriptionRunes = 5000
	MaxSKULength        = 64
	MaxPrice            = 1_000_000_000_000
	Currency            = "VND"
)

var (
	skuPattern      = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	imageKeyPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp|gif)$`)
)

func normalize(l store.Listing) store.Listing {
	l.Title = strings.TrimSpace(l.Title)
	l.BrandOther = strings.TrimSpace(l.BrandOther)
	if l.Currency == "" {
		l.Currency = Currency
	}
	l.Variants = slices.Clone(l.Variants)
	for i := range l.Variants {
		l.Variants[i].SKU = strings.TrimSpace(l.Variants[i].SKU)
	}
	return l
}

func validateListing(l store.Listing) error {
	if err := validateAttributes(l); err != nil {
		return err
	}
	title := strings.TrimSpace(l.Title)
	if n := utf8.RuneCountInString(title); n < 1 || n > MaxTitleRunes {
		return ErrTitleInvalid
	}
	if utf8.RuneCountInString(l.Description) > MaxDescriptionRunes {
		return ErrDescriptionTooLong
	}
	if l.Currency != Currency {
		return ErrCurrencyUnsupported
	}
	if l.Price < 1 || l.Price > MaxPrice {
		return ErrPriceInvalid
	}
	skus := map[string]bool{}
	for _, v := range l.Variants {
		if v.Price < 0 || v.Price > MaxPrice {
			return ErrVariantPriceInvalid
		}
		if v.ImageURL != "" && !imageKeyPattern.MatchString(v.ImageURL) {
			return ErrVariantImageInvalid
		}
		if v.SKU == "" {
			continue
		}
		if !skuPattern.MatchString(v.SKU) {
			return ErrSKUInvalid
		}
		if skus[v.SKU] {
			return &store.SKUTakenError{SKU: v.SKU}
		}
		skus[v.SKU] = true
	}
	return nil
}

func validateCreate(l store.Listing) error {
	if err := validateListing(l); err != nil {
		return err
	}
	if l.Stock < 0 {
		return ErrStockInvalid
	}
	for _, v := range l.Variants {
		if v.Stock < 0 {
			return ErrStockInvalid
		}
	}
	return nil
}

func validateUpdate(l store.Listing) error {
	if err := validateListing(l); err != nil {
		return err
	}
	for _, v := range l.Variants {
		if v.ID == "" && v.Stock < 0 {
			return ErrStockInvalid
		}
	}
	return nil
}

// ErrForbidden is returned when a caller tries to modify a listing they do not
// own. The handler maps it to codes.PermissionDenied.
var ErrForbidden = errors.New("not the listing owner")

// DefaultReservationTTL bounds how long a stock reservation is held before the
// sweeper releases it (AD3). A checkout that crashes before confirming frees its
// reserved stock after this window instead of leaking it.
const DefaultReservationTTL = 15 * time.Minute

// DefaultSweepInterval is how often ReservationSweeper runs when no (or a
// non-positive) interval is configured.
const DefaultSweepInterval = time.Minute

type ListingService struct {
	audit *auditx.Gate
	repo  store.ListingRepository
	// tx is the transactional writer used by the *WithEvent paths: it persists
	// the listing write and its outbox event in one transaction. When nil (e.g.
	// unit tests with only an in-memory repo), the *WithEvent methods fall back
	// to a plain repo write with no event — matching the prior no-emit behaviour.
	tx store.TxWriter
	// reservationTTL is the hold time stamped on new reservations; zero means
	// DefaultReservationTTL. Set via WithReservationTTL (RESERVATION_TTL).
	reservationTTL time.Duration
	// kw and ai screen listings on publish / content edit; either may be nil.
	kw KeywordMatcher
	ai Screener
	// ent resolves the seller plan limits for the create cap.
	ent   EntitlementsPort
	shops *ShopLinker
}

// WithScreener wires the keyword matcher and the AI screener (either may be nil;
// a missing screener fails safe to pending_review).
func (s *ListingService) WithScreener(kw KeywordMatcher, ai Screener) *ListingService {
	s.kw = kw
	s.ai = ai
	return s
}

func (s *ListingService) WithShopLinker(l *ShopLinker) *ListingService {
	s.shops = l
	return s
}

// WithReservationTTL sets how long new reservations hold stock before the
// sweeper may restore them. A non-positive ttl is ignored (the default stays).
// Returns the service for chaining; the constructors are unchanged.
func (s *ListingService) WithReservationTTL(ttl time.Duration) *ListingService {
	if ttl > 0 {
		s.reservationTTL = ttl
	}
	return s
}

// WithAudit attaches the audit gate used for admin updates, deletes and moderation.
func (s *ListingService) WithAudit(a *auditx.Gate) *ListingService {
	s.audit = a
	return s
}

// ReservationTTL returns the effective reservation hold time.
func (s *ListingService) ReservationTTL() time.Duration {
	if s.reservationTTL > 0 {
		return s.reservationTTL
	}
	return DefaultReservationTTL
}

func NewListingService(repo store.ListingRepository) *ListingService {
	return &ListingService{repo: repo, audit: auditx.NewGate(nil, nil)}
}

// NewListingServiceWithOutbox wires the transactional writer so every write also
// records its domain event in the same DB transaction (the outbox).
func NewListingServiceWithOutbox(repo store.ListingRepository, tx store.TxWriter) *ListingService {
	return &ListingService{repo: repo, tx: tx, audit: auditx.NewGate(nil, nil)}
}

// Get returns a single listing by id.
func (s *ListingService) Get(ctx context.Context, id string) (store.Listing, error) {
	return s.repo.Get(ctx, id)
}

// MaxBatchListingIDs caps GetMany.
const MaxBatchListingIDs = 100

// ErrTooManyListingIDs is returned by GetMany for more than MaxBatchListingIDs ids.
var ErrTooManyListingIDs = errors.New("too many ids (max 100)")

// GetMany reads the listings with the given ids in one store call, in the order
// of ids. A repeated id is returned once; empty and unknown ids are omitted.
func (s *ListingService) GetMany(ctx context.Context, ids []string) ([]store.Listing, error) {
	if len(ids) > MaxBatchListingIDs {
		return nil, ErrTooManyListingIDs
	}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil, nil
	}
	found, err := s.repo.GetByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	out := make([]store.Listing, 0, len(found))
	for _, id := range unique {
		if l, ok := found[id]; ok {
			out = append(out, l)
		}
	}
	return out, nil
}

// List returns a page of listings, newest first, optionally filtered by status.
func (s *ListingService) List(ctx context.Context, cursor string, pageSize int32, status store.ListingStatus) (store.Page, error) {
	return s.repo.List(ctx, cursor, pageSize, status)
}

// ListMine returns a page of the owner's own listings (the seller center).
func (s *ListingService) ListMine(ctx context.Context, ownerID string, filter store.ListingFilter, cursor string, pageSize int32) (store.Page, error) {
	return s.repo.ListByOwner(ctx, ownerID, filter, cursor, pageSize)
}

// Create stores a new listing owned by ownerID, assigning a server-side id when
// the caller left it empty. The handler emits ChangeType_CREATED on success.
func (s *ListingService) Create(ctx context.Context, l store.Listing, ownerID string) (store.Listing, error) {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	l.SellerID = ownerID
	l.Status = createStatus(l.Status)
	limit, err := s.createLimit(ctx, ownerID)
	if err != nil {
		return store.Listing{}, err
	}
	l.RequireSelling = l.Status == store.StatusPublished
	if err := s.ensureMaySell(ctx, ownerID, l.RequireSelling); err != nil {
		return store.Listing{}, err
	}
	created, err := s.repo.CreateCapped(ctx, l, limit)
	return created, capError(err, limit)
}

func (s *ListingService) ensureMaySell(ctx context.Context, sellerID string, publishing bool) error {
	if publishing {
		return s.shops.CheckSelling(ctx, sellerID)
	}
	return s.shops.Ensure(ctx, sellerID)
}

// Update replaces an existing listing. Only the owner may update it; the stored
// owner is preserved. The handler emits ChangeType_UPDATED.
func (s *ListingService) Update(ctx context.Context, l store.Listing, ownerID string) (store.Listing, error) {
	existing, err := s.repo.Get(ctx, l.ID)
	if err != nil {
		return store.Listing{}, err
	}
	if existing.SellerID != ownerID {
		return store.Listing{}, ErrForbidden
	}
	l.SellerID = existing.SellerID // owner is immutable
	return s.repo.Update(ctx, l)
}

// Delete removes a listing the caller owns. The handler emits
// ChangeType_DELETED with the removed listing.
func (s *ListingService) Delete(ctx context.Context, id, ownerID string) (store.Listing, error) {
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return store.Listing{}, err
	}
	if existing.SellerID != ownerID {
		return store.Listing{}, ErrForbidden
	}
	return s.repo.Delete(ctx, id)
}

// CreateWithEvent stores a new listing and records its domain event in the same
// transaction. It always assigns a new server-side id (a client-supplied one is
// ignored), validates the fields and sets the owner, then hands the persisted
// listing to enqueue (which builds the EventEnvelope) inside the write tx. When
// no transactional writer is wired it falls back to a plain create with no event.
func (s *ListingService) CreateWithEvent(ctx context.Context, l store.Listing, ownerID string, enqueue store.EnqueueFn) (store.Listing, error) {
	l = normalize(l)
	if err := validateCreate(l); err != nil {
		return store.Listing{}, err
	}
	l, err := withVariantOptions(l)
	if err != nil {
		return store.Listing{}, err
	}
	l.ID = uuid.NewString()
	l.SellerID = ownerID
	l.Status = createStatus(l.Status)
	l.RequireSelling = l.Status == store.StatusPublished
	if err := s.ensureMaySell(ctx, ownerID, l.RequireSelling); err != nil {
		return store.Listing{}, err
	}
	if l.RequireSelling {
		s.applyScreen(ctx, &l)
	}
	limit, err := s.createLimit(ctx, ownerID)
	if err != nil {
		return store.Listing{}, err
	}
	if s.tx == nil {
		created, err := s.repo.CreateCapped(ctx, l, limit)
		return created, capError(err, limit)
	}
	created, err := s.tx.CreateCappedTx(ctx, l, limit, enqueue)
	return created, capError(err, limit)
}

// UpdateWithEvent replaces an existing listing of the caller and records its
// domain event in the same transaction. The stored owner is preserved.
func (s *ListingService) UpdateWithEvent(ctx context.Context, l store.Listing, ownerID string, enqueue store.EnqueueFn) (store.Listing, error) {
	existing, err := s.repo.Get(ctx, l.ID)
	if err != nil {
		return store.Listing{}, err
	}
	if existing.SellerID != ownerID {
		return store.Listing{}, ErrForbidden
	}
	l = normalize(l)
	if err := validateUpdate(l); err != nil {
		return store.Listing{}, err
	}
	l, err = withVariantOptions(l)
	if err != nil {
		return store.Listing{}, err
	}
	if err := s.resolveSellerUpdate(ctx, existing, &l); err != nil {
		return store.Listing{}, err
	}
	l.SellerID = existing.SellerID // owner is immutable
	return s.writeUpdate(ctx, l, enqueue)
}

func (s *ListingService) writeUpdate(ctx context.Context, l store.Listing, enqueue store.EnqueueFn) (store.Listing, error) {
	if s.tx == nil {
		return s.repo.Update(ctx, l)
	}
	return s.tx.UpdateTx(ctx, l, enqueue)
}

// DeleteWithEvent removes a listing the caller owns and records its domain event
// in the same transaction.
func (s *ListingService) DeleteWithEvent(ctx context.Context, id, ownerID string, enqueue store.EnqueueFn) (store.Listing, error) {
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return store.Listing{}, err
	}
	if existing.SellerID != ownerID {
		return store.Listing{}, ErrForbidden
	}
	if store.IsLockedStatus(existing.Status, existing.ModerationReasonCode) {
		return store.Listing{}, ErrStatusLocked
	}
	if s.tx == nil {
		return s.repo.Delete(ctx, id)
	}
	return s.tx.DeleteUnlockedTx(ctx, id, enqueue)
}

// ReleaseStock releases the reservation reservationID: the quantity STORED on it
// is restored exactly once. A repeat, a release of a reservation the sweep
// already returned, and an unknown id are successful no-ops, each logged at WARN
// (a zero-row release is expected on a retry but can also mask a caller bug).
// The handler rejects an empty reservationID before this is called.
func (s *ListingService) ReleaseStock(ctx context.Context, reservationID string) error {
	outcome, err := s.repo.ReleaseReservation(ctx, reservationID)
	if err != nil {
		return err
	}
	switch outcome {
	case store.ReleaseUnknown:
		slog.WarnContext(ctx, "release of unknown reservation_id treated as no-op", "reservation_id", reservationID)
	case store.ReleaseNoOp:
		slog.WarnContext(ctx, "release of already released reservation treated as no-op", "reservation_id", reservationID)
	}
	return nil
}

// ReserveStockIdempotent reserves stock keyed on a stable reservationID so a
// retried checkout decrements exactly once. The reservation is held for the
// configured reservation TTL, after which SweepExpiredReservations restores it
// unless it was committed. Re-reserving the id of a released reservation fails
// with store.ErrReservationReleased. reservationID is required
// (store.ErrReservationIDRequired): there is no ledger-less decrement.
func (s *ListingService) ReserveStockIdempotent(ctx context.Context, reservationID, listingID, variantID string, quantity int32) error {
	return s.repo.ReserveStockIdempotent(ctx, reservationID, listingID, variantID, quantity, time.Now().Add(s.ReservationTTL()))
}

// SweepExpiredReservations releases reservations past their TTL and restores the
// reserved stock (AD3 domain side), returning how many were released. It is
// idempotent and safe to run on a periodic schedule (see ReservationSweeper).
func (s *ListingService) SweepExpiredReservations(ctx context.Context, now time.Time) (int, error) {
	return s.repo.SweepExpiredReservations(ctx, now)
}

func (s *ListingService) ReturnStock(ctx context.Context, key string, items []store.ReturnedUnits) error {
	err := s.repo.ReturnStock(ctx, key, items)
	if errors.Is(err, store.ErrReturnKeyTaken) || errors.Is(err, store.ErrReturnAboveReservation) || errors.Is(err, store.ErrReservationNotCommitted) {
		slog.WarnContext(ctx, "return of units refused", "return_key", key, "err", err)
	}
	return err
}

// CommitReservation makes an active reservation permanent so the TTL sweeper
// never restores it. Idempotent on reservationID. Errors are the repository
// sentinels ErrReservationReleased / ErrReservationNotFound; the handler maps
// them to FAILED_PRECONDITION / NOT_FOUND.
func (s *ListingService) CommitReservation(ctx context.Context, reservationID string) error {
	return s.repo.CommitReservation(ctx, reservationID)
}

func (s *ListingService) ReservationStates(ctx context.Context, ids []string) ([]store.ReservationState, error) {
	return s.repo.ReservationStates(ctx, ids)
}

func isSellerStatus(s store.ListingStatus) bool {
	return s == store.StatusDraft || s == store.StatusPublished
}

// createStatus lets a seller create only DRAFT or PUBLISHED; anything else is DRAFT.
func createStatus(requested store.ListingStatus) store.ListingStatus {
	if isSellerStatus(requested) {
		return requested
	}
	return store.StatusDraft
}

// resolveSellerUpdate decides the status of a seller write (the server owns
// status): locked listings are refused, rejected ones go to manual review, and
// a draft publish or content edit of a published listing is screened. It also
// carries the stored moderation fields over and pins the loaded version so a
// racing moderation decision is detected.
func (s *ListingService) resolveSellerUpdate(ctx context.Context, existing store.Listing, l *store.Listing) error {
	stored := existing.Status
	if store.IsLockedStatus(stored, existing.ModerationReasonCode) {
		return ErrStatusLocked
	}
	requested := l.Status
	l.ModerationReasonCode = existing.ModerationReasonCode
	l.ModerationNote = existing.ModerationNote
	l.ModerationDecidedAt = existing.ModerationDecidedAt
	l.ScreenFlags = existing.ScreenFlags
	l.SubmittedAt = existing.SubmittedAt
	l.LoadedStatus = existing.Status
	l.LoadedUpdatedAt = existing.UpdatedAt

	switch {
	case stored == store.StatusRejected:
		s.applyScreen(ctx, l)
		l.Status = store.StatusPendingReview
		if l.SubmittedAt.IsZero() || existing.SubmittedAt.Equal(l.SubmittedAt) {
			l.SubmittedAt = time.Now()
		}
	case isSellerStatus(stored):
		eff := stored
		if isSellerStatus(requested) {
			eff = requested
		}
		l.Status = eff
		if eff == store.StatusPublished && stored == store.StatusDraft {
			if err := s.shops.CheckSelling(ctx, existing.SellerID); err != nil {
				return err
			}
			l.RequireSelling = true
		}
		if eff == store.StatusPublished && (stored == store.StatusDraft || contentChanged(existing, *l)) {
			s.applyScreen(ctx, l)
		}
	case stored == store.StatusHeld:
		s.resolveHeldUpdate(ctx, existing, requested, l)
	default:
		// pending_review and other server-only statuses are sticky.
		l.Status = existing.Status
	}
	return nil
}

func contentChanged(existing, l store.Listing) bool {
	return l.Title != existing.Title || l.Description != existing.Description || l.CategoryID != existing.CategoryID || addsScreenedText(existing, l)
}

func screenedExtraText(l store.Listing) []string {
	var out []string
	if l.BrandOther != "" {
		out = append(out, l.BrandOther)
	}
	for _, v := range l.Variants {
		for _, o := range v.Options {
			if o.CustomText != "" {
				out = append(out, o.CustomText)
			}
		}
		if v.SKU != "" {
			out = append(out, v.SKU)
		}
	}
	return out
}

func addsScreenedText(existing, l store.Listing) bool {
	stored := screenedExtraText(existing)
	return slices.ContainsFunc(screenedExtraText(l), func(text string) bool { return !slices.Contains(stored, text) })
}

func (s *ListingService) resolveHeldUpdate(ctx context.Context, existing store.Listing, requested store.ListingStatus, l *store.Listing) {
	l.Status = existing.Status
	if requested == store.StatusDraft {
		l.Status = requested
		return
	}
	if !contentChanged(existing, *l) {
		return
	}
	s.applyScreen(ctx, l)
	if l.Status == store.StatusPublished {
		l.Status = existing.Status
	}
}

// applyScreen screens l and sets Status (published or pending_review),
// ScreenFlags and SubmittedAt. A keyword hit skips the AI; a missing screener,
// an AI error or any non-ALLOW verdict goes to pending_review.
func (s *ListingService) applyScreen(ctx context.Context, l *store.Listing) {
	status, flags := s.screen(ctx, *l)
	l.Status = status
	l.ScreenFlags = flags
	if status == store.StatusPendingReview {
		l.SubmittedAt = time.Now()
	}
}

const maxAIDescriptionRunes = 8000

func (s *ListingService) screen(ctx context.Context, l store.Listing) (store.ListingStatus, []store.ScreenFlag) {
	description := strings.Join(append(screenedExtraText(l), l.Description), "\n")
	if s.kw != nil {
		if hits := s.kw.Match(l.Title + "\n" + description); len(hits) > 0 {
			flags := make([]store.ScreenFlag, 0, len(hits))
			for _, h := range hits {
				flags = append(flags, store.ScreenFlag{Keyword: h})
			}
			return store.StatusPendingReview, flags
		}
	}
	if s.ai == nil || utf8.RuneCountInString(description) > maxAIDescriptionRunes {
		return store.StatusPendingReview, nil
	}
	res, err := s.ai.ScreenListing(ctx, screen.ScreenInput{ListingID: l.ID, Title: l.Title, Description: description, CategoryID: l.CategoryID})
	if err != nil {
		slog.WarnContext(ctx, "listing screen failed, routing to review", "listing_id", l.ID, "err", err)
		return store.StatusPendingReview, nil
	}
	if res.GetVerdict() == aiv1.ScreenVerdict_SCREEN_VERDICT_ALLOW {
		return store.StatusPublished, []store.ScreenFlag{}
	}
	var flags []store.ScreenFlag
	for _, reason := range res.GetReasons() {
		flags = append(flags, store.ScreenFlag{Reason: enumtext.Of(reason)})
	}
	if res.GetUnreadable() {
		flags = append(flags, store.ScreenFlag{Unreadable: true})
	}
	return store.StatusPendingReview, flags
}
