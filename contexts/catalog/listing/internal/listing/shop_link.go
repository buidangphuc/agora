package listing

import (
	"context"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

const shopLookupTimeout = 2 * time.Second

type ShopCopy interface {
	HasShop(ctx context.Context, ownerID string) (bool, error)
	ApplyShop(ctx context.Context, shop store.Shop) error
}

type ShopLinker struct {
	copies ShopCopy
	shops  shopv1.ShopServiceClient
	fp     *kafkax.Fingerprinter
	logger *slog.Logger
}

func NewShopLinker(copies ShopCopy, shops shopv1.ShopServiceClient, fp *kafkax.Fingerprinter, logger *slog.Logger) *ShopLinker {
	if logger == nil {
		logger = slog.Default()
	}
	return &ShopLinker{copies: copies, shops: shops, fp: fp, logger: logger}
}

func (l *ShopLinker) Ensure(ctx context.Context, ownerID string) {
	if l == nil || ownerID == "" {
		return
	}
	if err := l.ensure(ctx, ownerID); err != nil {
		l.logger.WarnContext(ctx, "shop not linked", "owner_fp", l.fp.Of([]byte(ownerID)), "err", err)
	}
}

func (l *ShopLinker) ensure(ctx context.Context, ownerID string) error {
	known, err := l.copies.HasShop(ctx, ownerID)
	if err != nil || known {
		return err
	}
	lookup, cancel := context.WithTimeout(ctx, shopLookupTimeout)
	defer cancel()
	resp, err := l.shops.GetShop(lookup, &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_OwnerId{OwnerId: ownerID}})
	if err != nil {
		return err
	}
	s := resp.GetShop()
	return l.copies.ApplyShop(ctx, store.Shop{
		ShopID: s.GetShopId(), OwnerID: s.GetOwnerId(), Status: enumtext.Of(s.GetStatus()),
		Province: enumtext.Of(s.GetProvince()), Version: s.GetVersion(),
	})
}
