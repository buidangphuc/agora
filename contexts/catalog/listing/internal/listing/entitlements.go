package listing

import (
	"context"
	"errors"
	"fmt"
	"time"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const entitlementsTimeout = 2 * time.Second

var ErrEntitlementsUnavailable = errors.New("entitlements unavailable")

const unlimited int64 = -1

type Entitlements struct {
	MaxListings      int64
	FeaturedListings int64
}

type EntitlementsPort interface {
	Get(ctx context.Context, sellerID string) (Entitlements, error)
}

type grpcEntitlements struct {
	client promotionv1.SubscriptionServiceClient
}

func NewGRPCEntitlements(client promotionv1.SubscriptionServiceClient) EntitlementsPort {
	return &grpcEntitlements{client: client}
}

func (g *grpcEntitlements) Get(ctx context.Context, sellerID string) (Entitlements, error) {
	ctx, cancel := context.WithTimeout(ctx, entitlementsTimeout)
	defer cancel()
	resp, err := g.client.GetEntitlements(ctx, &promotionv1.GetEntitlementsRequest{SellerId: sellerID})
	if err != nil {
		return Entitlements{}, fmt.Errorf("%w: %w", ErrEntitlementsUnavailable, err)
	}
	maxL, err := allowance(resp.GetPlanLimits().GetMaxListings(), "max_listings")
	if err != nil {
		return Entitlements{}, err
	}
	featured, err := allowance(resp.GetPlanLimits().GetFeaturedListings(), "featured_listings")
	if err != nil {
		return Entitlements{}, err
	}
	return Entitlements{MaxListings: maxL, FeaturedListings: featured}, nil
}

func allowance(a *promotionv1.PlanAllowance, name string) (int64, error) {
	switch {
	case a == nil:
		return 0, fmt.Errorf("%w: limit %s missing", ErrEntitlementsUnavailable, name)
	case a.GetUnlimited():
		return unlimited, nil
	case a.GetCount() < 0:
		return 0, fmt.Errorf("%w: limit %s is negative", ErrEntitlementsUnavailable, name)
	}
	return a.GetCount(), nil
}
