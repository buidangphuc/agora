package consumer

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

const (
	typeShopChanged = "platform.shop.v1.ShopChanged"
	typeShopErased  = "platform.shop.v1.ShopErased"
)

func NewShopStatusHandler(pool *pgxpool.Pool, cfg Config) consume.Handler {
	repo := store.NewPostgresShopStatusRepository(pool).WithTombstoneSecret(cfg.TombstoneSecret)
	return func(ctx context.Context, rec consume.Record) error {
		env, err := decode(rec)
		if err != nil {
			return err
		}
		switch env.GetType() {
		case typeShopChanged:
			var ev shopv1.ShopChanged
			if err := unpack(env, &ev); err != nil {
				return err
			}
			status := enumtext.Of(ev.GetStatus())
			if err := requiredShop(ev.GetShopId(), ev.GetOwnerId()); err != nil {
				return err
			}
			if err := required("status", status); err != nil {
				return err
			}
			if ev.GetVersion() < 1 {
				return consume.Permanent(errors.New("version is required"))
			}
			if err := repo.Apply(ctx, store.ShopStatus{
				ShopID: ev.GetShopId(), OwnerID: ev.GetOwnerId(), Status: status, Version: ev.GetVersion(),
			}); err != nil {
				return err
			}
			cfg.logger().DebugContext(ctx, "shop status event applied", "key_fp", logx.PrincipalFP(ev.GetOwnerId()), "status", status)
		case typeShopErased:
			var ev shopv1.ShopErased
			if err := unpack(env, &ev); err != nil {
				return err
			}
			if err := requiredShop(ev.GetShopId(), ev.GetOwnerId()); err != nil {
				return err
			}
			if err := repo.Delete(ctx, ev.GetShopId(), ev.GetOwnerId()); err != nil {
				return err
			}
			cfg.logger().DebugContext(ctx, "shop erased event applied", "key_fp", logx.PrincipalFP(ev.GetOwnerId()))
		}
		return nil
	}
}

func requiredShop(shopID, ownerID string) error {
	if err := required("shop_id", shopID); err != nil {
		return err
	}
	return required("owner_id", ownerID)
}
