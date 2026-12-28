package listing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

const (
	ImportWardCode   = "00008"
	openShopsPage    = 200
	importTimeout    = 10 * time.Second
	fallbackNameRune = 6
)

var ErrShopsNotOpened = errors.New("not every seller and product has a shop")

type OpenShopsStore interface {
	ShopCopy
	SellersAfter(ctx context.Context, after string, limit int) ([]string, error)
	SellerErased(ctx context.Context, sellerID string) (bool, error)
	CopyFeatured(ctx context.Context, shopID, ownerID string, ids []string) error
	WithoutShop(ctx context.Context) (listings, bundles int, err error)
}

type ShopOpener struct {
	repo        OpenShopsStore
	storefronts store.StorefrontRepository
	shops       shopv1.ShopServiceClient
	fp          *kafkax.Fingerprinter
	logger      *slog.Logger
}

func NewShopOpener(repo OpenShopsStore, storefronts store.StorefrontRepository, shops shopv1.ShopServiceClient,
	fp *kafkax.Fingerprinter, logger *slog.Logger) *ShopOpener {
	return &ShopOpener{repo: repo, storefronts: storefronts, shops: shops, fp: fp, logger: logger}
}

type openCounts struct{ sellers, opened, present, failed int }

func (o *ShopOpener) Run(ctx context.Context, out io.Writer) error {
	var n openCounts
	after := ""
	for {
		page, err := o.repo.SellersAfter(ctx, after, openShopsPage)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			break
		}
		for _, seller := range page {
			if err := ctx.Err(); err != nil {
				return err
			}
			o.seller(ctx, seller, &n)
		}
		after = page[len(page)-1]
	}
	listings, bundles, err := o.repo.WithoutShop(ctx)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "sellers=%d opened=%d present=%d failed=%d listings_without_shop=%d bundles_without_shop=%d\n",
		n.sellers, n.opened, n.present, n.failed, listings, bundles); err != nil {
		return err
	}
	if n.failed+listings+bundles > 0 {
		return ErrShopsNotOpened
	}
	return nil
}

func (o *ShopOpener) seller(ctx context.Context, seller string, n *openCounts) {
	erased, err := o.repo.SellerErased(ctx, seller)
	if err == nil && erased {
		return
	}
	n.sellers++
	created := false
	if err == nil {
		created, err = o.open(ctx, seller)
	}
	switch {
	case err == nil && created:
		n.opened++
	case err == nil:
		n.present++
	default:
		if status.Code(err) == codes.PermissionDenied {
			if erased, lookErr := o.repo.SellerErased(ctx, seller); lookErr == nil && erased {
				return
			}
		}
		n.failed++
		o.logger.WarnContext(ctx, "shop not opened", "owner_fp", o.fp.Of([]byte(seller)), "err", err)
	}
}

func (o *ShopOpener) open(ctx context.Context, seller string) (bool, error) {
	front, err := o.storefronts.GetBySeller(ctx, seller)
	if err != nil && !errors.Is(err, store.ErrStorefrontNotFound) {
		return false, err
	}
	call, cancel := context.WithTimeout(ctx, importTimeout)
	defer cancel()
	resp, err := o.shops.ImportShop(call, &shopv1.ImportShopRequest{
		OwnerId: seller, Name: importName(front.DisplayName, seller), Slug: front.Slug,
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: ImportWardCode,
		Tagline: importTagline(front.Tagline), Theme: importTheme(front.Theme),
	})
	if err != nil {
		return false, err
	}
	shop := copyOfShop(resp.GetShop())
	if err := o.repo.ApplyShop(ctx, shop); err != nil {
		return false, err
	}
	err = o.repo.CopyFeatured(ctx, shop.ShopID, seller, front.FeaturedListingIDs)
	if errors.Is(err, store.ErrSellerErased) {
		err = nil
	}
	return resp.GetCreated(), err
}

func shopText(v string, maxRunes int) (string, bool) {
	v = strings.TrimSpace(v)
	ok := utf8.ValidString(v) && utf8.RuneCountInString(v) <= maxRunes && !strings.ContainsFunc(v, unicode.IsControl)
	return v, ok
}

func importName(displayName, seller string) string {
	if name, ok := shopText(displayName, MaxDisplayNameRunes); ok && name != "" {
		return name
	}
	id := []rune(seller)
	return "Shop #" + string(id[:min(fallbackNameRune, len(id))])
}

func importTagline(v string) string {
	if tagline, ok := shopText(v, MaxTaglineRunes); ok {
		return tagline
	}
	return ""
}

func importTheme(v string) shopv1.ShopTheme {
	switch v {
	case "default":
		return shopv1.ShopTheme_SHOP_THEME_DEFAULT
	case "dark":
		return shopv1.ShopTheme_SHOP_THEME_DARK
	case "festive":
		return shopv1.ShopTheme_SHOP_THEME_FESTIVE
	}
	return shopv1.ShopTheme_SHOP_THEME_UNSPECIFIED
}
