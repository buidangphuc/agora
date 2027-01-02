package listing

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	aiv1 "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/screen"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

// ErrTitleRequired is returned when a bundle create omits the title. The handler
// maps it to codes.InvalidArgument.
var ErrTitleRequired = errors.New("bundle title must be 1 to 120 characters")

const MaxBundleTitleRunes = 120

const (
	MinBundleListings = 2
	MaxBundleListings = 10
)

// BundleService holds the bundle business logic (F5), independent of gRPC and of
// storage. It mirrors ListingService: depend on a repository
// port, return domain values, let the handler adapt to protobuf.
type BundleService struct {
	repo     store.BundleRepository
	listings store.ListingRepository
	shops    *ShopLinker
	kw       KeywordMatcher
	ai       Screener
}

var (
	ErrBundleListingCount     = errors.New("a bundle needs 2 to 10 listings")
	ErrBundleDuplicateListing = errors.New("a bundle cannot repeat a listing")
	ErrBundleListingNotOwned  = errors.New("listing not found or not yours")
	ErrBundleVariantListing   = errors.New("a listing with variants cannot be bundled")
	ErrBundlePrice            = errors.New("bundle price must be above 0 and below the sum of the listings")
	ErrBundleTitleRefused     = errors.New("bundle title is not allowed")
	ErrBundleScreenDown       = errors.New("the bundle title cannot be checked now")
)

func NewBundleService(repo store.BundleRepository, listings store.ListingRepository) *BundleService {
	return &BundleService{repo: repo, listings: listings}
}

func (s *BundleService) WithShopLinker(l *ShopLinker) *BundleService {
	s.shops = l
	return s
}

func (s *BundleService) WithScreener(kw KeywordMatcher, ai Screener) *BundleService {
	s.kw = kw
	s.ai = ai
	return s
}

// Create stores a new bundle for the calling seller. It is owner-scoped: the
// stored seller_id is always the authenticated ownerID, so a seller can never
// create a bundle attributed to another seller regardless of request contents.
// The id is server-assigned. An anonymous caller (empty ownerID) is rejected.
func (s *BundleService) Create(ctx context.Context, b store.Bundle, ownerID string) (store.Bundle, error) {
	if ownerID == "" {
		return store.Bundle{}, ErrForbidden
	}
	b.Title = strings.TrimSpace(b.Title)
	if n := utf8.RuneCountInString(b.Title); n < 1 || n > MaxBundleTitleRunes {
		return store.Bundle{}, ErrTitleRequired
	}
	if n := len(b.ListingIDs); n < MinBundleListings || n > MaxBundleListings {
		return store.Bundle{}, ErrBundleListingCount
	}
	seen := make(map[string]struct{}, len(b.ListingIDs))
	for _, id := range b.ListingIDs {
		if _, dup := seen[id]; dup {
			return store.Bundle{}, ErrBundleDuplicateListing
		}
		seen[id] = struct{}{}
	}
	found, err := s.listings.GetByIDs(ctx, b.ListingIDs)
	if err != nil {
		return store.Bundle{}, err
	}
	var sum int64
	for _, id := range b.ListingIDs {
		l, ok := found[id]
		if !ok || l.SellerID != ownerID {
			return store.Bundle{}, ErrBundleListingNotOwned
		}
		if len(l.Variants) > 0 {
			return store.Bundle{}, ErrBundleVariantListing
		}
		sum += l.Price
	}
	if b.BundlePrice <= 0 || b.BundlePrice >= sum {
		return store.Bundle{}, limitError(ErrBundlePrice, "below", sum)
	}
	if err := s.screenTitle(ctx, b.Title); err != nil {
		return store.Bundle{}, err
	}
	b.SellerID = ownerID // owner is server-forced, never client-supplied
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	if b.ListingIDs == nil {
		b.ListingIDs = []string{}
	}
	if err := s.shops.Ensure(ctx, ownerID); err != nil {
		return store.Bundle{}, err
	}
	return s.repo.Create(ctx, b)
}

// Get resolves a bundle by id, or ErrBundleNotFound.
func (s *BundleService) Get(ctx context.Context, id string) (store.Bundle, error) {
	return s.repo.Get(ctx, id)
}

// ListBySeller returns a keyset page of the seller's bundles.
func (s *BundleService) ListBySeller(ctx context.Context, sellerID, cursor string, pageSize int32) (store.BundlePage, error) {
	return s.repo.ListBySeller(ctx, sellerID, cursor, pageSize)
}

func (s *BundleService) screenTitle(ctx context.Context, title string) error {
	if s.kw != nil && len(s.kw.Match(title)) > 0 {
		return ErrBundleTitleRefused
	}
	if s.ai == nil {
		return nil
	}
	res, err := s.ai.ScreenListing(ctx, screen.ScreenInput{Title: title})
	if err != nil {
		slog.WarnContext(ctx, "bundle title screen failed", "err", err)
		return ErrBundleScreenDown
	}
	if res.GetVerdict() != aiv1.ScreenVerdict_SCREEN_VERDICT_ALLOW {
		return ErrBundleTitleRefused
	}
	return nil
}
