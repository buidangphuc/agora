package rpc

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

var themes = map[shopv1.ShopTheme]string{
	shopv1.ShopTheme_SHOP_THEME_DEFAULT: shop.ThemeDefault,
	shopv1.ShopTheme_SHOP_THEME_DARK:    shop.ThemeDark,
	shopv1.ShopTheme_SHOP_THEME_FESTIVE: shop.ThemeFestive,
}

func themeMessage(theme string) shopv1.ShopTheme {
	for k, v := range themes {
		if v == theme {
			return k
		}
	}
	return shopv1.ShopTheme_SHOP_THEME_UNSPECIFIED
}

func (h *Handler) message(p auth.Principal, s shop.Shop) *shopv1.Shop {
	m := &shopv1.Shop{
		ShopId:        s.ID,
		OwnerId:       s.OwnerID,
		Name:          s.Name,
		Slug:          s.Slug,
		Status:        events.Status(s.Status()),
		Province:      s.Province,
		Tagline:       s.Tagline,
		BannerUrl:     h.objects.PublicURL(s.BannerKey),
		Theme:         themeMessage(s.Theme),
		Version:       s.Version,
		ClosedByOwner: s.ClosedByOwner,
		CreatedAt:     timestamppb.New(s.CreatedAt),
	}
	if seesPrivate(p, s) {
		m.WardCode = s.WardCode
		if s.Suspended {
			if isStaff(p, staffperm.ShopView) {
				m.SuspendReason = s.SuspendReason
			}
			m.SuspendReasonCode = suspendCodeMessage(s.SuspendCode)
		}
	}
	return m
}
