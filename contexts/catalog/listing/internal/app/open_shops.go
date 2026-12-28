package app

import (
	"context"
	"fmt"
	"io"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/upstream"
)

const shopImportScope = "shop.import"

func OpenShops(ctx context.Context, s config.Settings, out io.Writer) error {
	logger := logx.New(s.Runtime, serviceName)
	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	conn, err := upstream.NewClient(s.Upstream.ShopAddr, upstream.AsService(servicePrincipal, shopImportScope))
	if err != nil {
		return fmt.Errorf("dial shop at %s: %w", s.Upstream.ShopAddr, err)
	}
	defer func() { _ = conn.Close() }()
	outStore, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		return err
	}
	copies := store.NewShopCopies(store.NewPostgresListingRepository(pool), store.NewPgTxWriter(pool, outStore), events.EnqueueChanged())
	opener := listing.NewShopOpener(copies, store.NewPostgresStorefrontRepository(pool),
		shopv1.NewShopServiceClient(conn), fp, logger)
	return opener.Run(ctx, out)
}
