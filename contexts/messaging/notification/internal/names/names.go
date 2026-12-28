package names

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/upstream"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

const (
	principalID    = "service-notification"
	lookupTimeout  = 2 * time.Second
	lookupOverhead = 500 * time.Millisecond
	fallbackIDLen  = 6
)

var principalScopes = []string{"shop.read", "identity.read"}

type Resolver struct {
	conns    []*grpc.ClientConn
	shops    shopv1.ShopServiceClient
	profiles identityv1.PublicProfileServiceClient
	logger   *slog.Logger
}

func New(shopAddr, identityAddr string, logger *slog.Logger) (*Resolver, error) {
	if logger == nil {
		logger = slog.Default()
	}
	opts := []upstream.Option{upstream.AsService(principalID, principalScopes...), upstream.WithTimeout(lookupTimeout)}
	shop, err := upstream.NewClient(shopAddr, opts...)
	if err != nil {
		return nil, fmt.Errorf("dial shop: %w", err)
	}
	identity, err := upstream.NewClient(identityAddr, opts...)
	if err != nil {
		_ = shop.Close()
		return nil, fmt.Errorf("dial identity: %w", err)
	}
	return &Resolver{
		conns:    []*grpc.ClientConn{shop, identity},
		shops:    shopv1.NewShopServiceClient(shop),
		profiles: identityv1.NewPublicProfileServiceClient(identity),
		logger:   logger,
	}, nil
}

func (r *Resolver) Close() {
	for _, c := range r.conns {
		_ = c.Close()
	}
}

func (r *Resolver) ResolveSenderName(ctx context.Context, senderID, sellerID string) string {
	if senderID == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout+lookupOverhead)
	defer cancel()

	if sellerID != "" && sellerID == senderID {
		return r.shopName(ctx, senderID)
	}
	res, err := r.profiles.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{senderID}})
	if err != nil {
		r.logger.WarnContext(ctx, "user name lookup failed", "err", err)
		return ""
	}
	for _, p := range res.GetProfiles() {
		if p.GetUserId() == senderID {
			return strings.TrimSpace(p.GetDisplayName())
		}
	}
	return ""
}

func (r *Resolver) shopName(ctx context.Context, ownerID string) string {
	res, err := r.shops.BatchGetShops(ctx, &shopv1.BatchGetShopsRequest{OwnerIds: []string{ownerID}})
	if err != nil {
		r.logger.WarnContext(ctx, "shop name lookup failed", "err", err)
	}
	for _, shop := range res.GetShops() {
		if shop.GetOwnerId() == ownerID {
			if name := strings.TrimSpace(shop.GetName()); name != "" {
				return name
			}
		}
	}
	id := []rune(ownerID)
	return "Shop #" + string(id[:min(fallbackIDLen, len(id))])
}
