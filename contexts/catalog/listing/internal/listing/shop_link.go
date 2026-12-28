package listing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

const shopLookupTimeout = 2 * time.Second

type ShopCopy interface {
	HasShop(ctx context.Context, ownerID string) (bool, error)
	SellingBlock(ctx context.Context, sellerID string) (string, error)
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

func (l *ShopLinker) Ensure(ctx context.Context, ownerID string) error {
	if l == nil || ownerID == "" {
		return nil
	}
	known, err := l.copies.HasShop(ctx, ownerID)
	if err != nil || known {
		return err
	}
	err = l.fetch(ctx, &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_OwnerId{OwnerId: ownerID}})
	switch status.Code(err) {
	case codes.OK, codes.Unknown:
		return err
	case codes.NotFound:
		return store.ErrShopRequired
	}
	l.logger.WarnContext(ctx, "shop not linked", "owner_fp", l.fp.Of([]byte(ownerID)), "err", err)
	return fmt.Errorf("%w: %w", ErrShopUnavailable, err)
}

func (l *ShopLinker) Block(ctx context.Context, sellerID string) (string, error) {
	if l == nil {
		return "", nil
	}
	if err := l.Ensure(ctx, sellerID); err != nil && !errors.Is(err, store.ErrShopRequired) {
		return "", err
	}
	return l.copies.SellingBlock(ctx, sellerID)
}

func (l *ShopLinker) CheckSelling(ctx context.Context, sellerID string) error {
	if l == nil {
		return nil
	}
	if err := l.Ensure(ctx, sellerID); err != nil {
		return err
	}
	block, err := l.copies.SellingBlock(ctx, sellerID)
	if err != nil {
		return err
	}
	if block != "" {
		return store.ErrShopNotSelling
	}
	return nil
}

func (l *ShopLinker) LinkShop(ctx context.Context, shopID string) error {
	err := l.fetch(ctx, &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_ShopId{ShopId: shopID}})
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.NotFound:
		return store.ErrShopNotFound
	case codes.Unknown:
		return err
	}
	return fmt.Errorf("%w: %w", ErrShopUnavailable, err)
}

func (l *ShopLinker) fetch(ctx context.Context, req *shopv1.GetShopRequest) error {
	lookup, cancel := context.WithTimeout(ctx, shopLookupTimeout)
	defer cancel()
	resp, err := l.shops.GetShop(lookup, req)
	if err != nil {
		return err
	}
	return l.copies.ApplyShop(ctx, copyOfShop(resp.GetShop()))
}

func copyOfShop(s *shopv1.Shop) store.Shop {
	return store.Shop{
		ShopID: s.GetShopId(), OwnerID: s.GetOwnerId(), Status: enumtext.Of(s.GetStatus()),
		Province: enumtext.Of(s.GetProvince()), Version: s.GetVersion(),
	}
}
