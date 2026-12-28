package listing

import (
	"context"
	"errors"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

var ErrShopUnavailable = errors.New("shop unavailable")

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
