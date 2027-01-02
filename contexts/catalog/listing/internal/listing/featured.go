package listing

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

var ErrShopUnavailable = errors.New("shop unavailable")

var ErrFeaturedInvalid = errors.New("featured listing ids are invalid")

var ErrTooManyFeatured = errors.New("too many featured listings (max 6)")

var ErrFeaturedLimit = errors.New("featured listings exceed plan limit")

const MaxFeatured = 6

type FeaturedStore interface {
	ShopOwner(ctx context.Context, shopID string) (string, error)
	SetFeatured(ctx context.Context, shopID, ownerID string, ids []string) error
	FeaturedIDs(ctx context.Context, shopID string, publishedOnly bool) ([]string, error)
}

type FeaturedService struct {
	repo     FeaturedStore
	listings store.ListingRepository
	linker   *ShopLinker
	ent      EntitlementsPort
}

func NewFeaturedService(repo FeaturedStore, listings store.ListingRepository, linker *ShopLinker) *FeaturedService {
	return &FeaturedService{repo: repo, listings: listings, linker: linker}
}

func (s *FeaturedService) WithEntitlements(p EntitlementsPort) *FeaturedService {
	s.ent = p
	return s
}

func (s *FeaturedService) Set(ctx context.Context, shopID, callerID string, ids []string) ([]string, error) {
	owner, err := s.repo.ShopOwner(ctx, shopID)
	if errors.Is(err, store.ErrShopNotFound) {
		if err = s.linker.LinkShop(ctx, shopID); err == nil {
			owner, err = s.repo.ShopOwner(ctx, shopID)
		}
	}
	if err != nil {
		return nil, err
	}
	if callerID == "" || callerID != owner {
		return nil, ErrForbidden
	}
	if err := checkFeaturedPlan(ctx, s.ent, len(ids), owner); err != nil {
		return nil, err
	}
	if err := validateFeatured(ctx, s.ent, s.listings, ids, owner); err != nil {
		return nil, err
	}
	if err := s.repo.SetFeatured(ctx, shopID, owner, ids); err != nil {
		if errors.Is(err, store.ErrFeaturedGone) {
			return nil, ErrFeaturedInvalid
		}
		return nil, err
	}
	return ids, nil
}

func (s *FeaturedService) List(ctx context.Context, shopID, callerID string) ([]string, error) {
	owner, err := s.repo.ShopOwner(ctx, shopID)
	if errors.Is(err, store.ErrShopNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.repo.FeaturedIDs(ctx, shopID, callerID != owner)
}

func validateFeatured(ctx context.Context, ent EntitlementsPort, listings store.ListingRepository, ids []string, ownerID string) error {
	if len(ids) == 0 {
		return nil
	}
	if ent == nil && len(ids) > MaxFeatured {
		return ErrTooManyFeatured
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup || id == "" {
			return ErrFeaturedInvalid
		}
		seen[id] = struct{}{}
	}
	if listings == nil {
		return nil
	}
	found, err := listings.GetByIDs(ctx, ids)
	if err != nil {
		return err
	}
	owned := make(map[string]struct{}, len(found))
	for _, l := range found {
		if l.SellerID == ownerID {
			owned[l.ID] = struct{}{}
		}
	}
	for _, id := range ids {
		if _, ok := owned[id]; !ok {
			return ErrFeaturedInvalid
		}
	}
	return nil
}

func checkFeaturedPlan(ctx context.Context, plans EntitlementsPort, n int, ownerID string) error {
	if n == 0 || plans == nil {
		return nil
	}
	ent, err := plans.Get(ctx, ownerID)
	if err != nil {
		if errors.Is(err, ErrEntitlementsUnavailable) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrEntitlementsUnavailable, err)
	}
	if ent.FeaturedListings >= 0 && int64(n) > ent.FeaturedListings {
		return limitError(ErrFeaturedLimit, "limit", ent.FeaturedListings)
	}
	return nil
}
