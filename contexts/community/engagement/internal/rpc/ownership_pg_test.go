package rpc_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func postgresPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func eachStore(t *testing.T, rule func(t *testing.T, h *rpc.Handler)) {
	t.Helper()
	t.Run("memory", func(t *testing.T) {
		rule(t, newHandler(t, deps{
			repo:        storetest.NewFakeRepository(),
			collections: engagement.NewCollectionService(storetest.NewFakeCollectionRepository(), discardLogger()),
		}))
	})
	t.Run("postgres", func(t *testing.T) {
		pool := postgresPool(t)
		facts, err := outbox.NewStore(pool, "engagement_outbox_events")
		if err != nil {
			t.Fatal(err)
		}
		rule(t, newHandler(t, deps{
			repo:        store.NewPostgresRepository(pool, facts),
			collections: engagement.NewCollectionService(store.NewPostgresCollectionRepository(pool), discardLogger()),
		}))
	})
}

func member(id string) context.Context {
	return principalCtx(id, auth.TypeUser, "engagement:read", "engagement:write")
}

func ok[T any](t *testing.T) func(T, error) T {
	return func(res T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatalf("%T: %v", res, err)
		}
		return res
	}
}

func TestACollectionOfAnotherUserAnswersLikeAMissingOne(t *testing.T) {
	eachStore(t, func(t *testing.T, h *rpc.Handler) {
		owner, stranger := member("user-a"), member("user-b")
		collect := func(ctx context.Context, listing string) string {
			created := ok[*engagementv1.CreateCollectionResponse](t)(h.CreateCollection(ctx, &engagementv1.CreateCollectionRequest{Name: "Nhà đẹp"}))
			id := created.GetCollection().GetId()
			ok[*engagementv1.AddToCollectionResponse](t)(h.AddToCollection(ctx, &engagementv1.AddToCollectionRequest{CollectionId: id, ListingId: listing}))
			return id
		}
		id, strangers := collect(owner, "L1"), collect(stranger, "L3")

		calls := map[string]func(collection string) error{
			"add": func(collection string) error {
				return e(h.AddToCollection(stranger, &engagementv1.AddToCollectionRequest{CollectionId: collection, ListingId: "L2"}))
			},
			"remove": func(collection string) error {
				return e(h.RemoveFromCollection(stranger, &engagementv1.RemoveFromCollectionRequest{CollectionId: collection, ListingId: "L1"}))
			},
			"list": func(collection string) error {
				return e(h.ListCollectionItems(stranger, &engagementv1.ListCollectionItemsRequest{CollectionId: collection}))
			},
		}
		for name, call := range calls {
			foreign, missing := status.Convert(call(id)), status.Convert(call(uuid.NewString()))
			if foreign.Code() != codes.NotFound {
				t.Errorf("%s on a foreign collection = %v, want NotFound", name, foreign.Code())
			}
			if foreign.Code() != missing.Code() || foreign.Message() != missing.Message() {
				t.Errorf("%s tells a foreign collection (%v) from a missing one (%v)", name, foreign, missing)
			}
		}

		for _, want := range []struct {
			who                 string
			ctx                 context.Context
			collection, listing string
		}{{"owner", owner, id, "L1"}, {"stranger", stranger, strangers, "L3"}} {
			items := ok[*engagementv1.ListCollectionItemsResponse](t)(h.ListCollectionItems(want.ctx, &engagementv1.ListCollectionItemsRequest{CollectionId: want.collection}))
			if !slices.Equal(items.GetListingIds(), []string{want.listing}) || items.GetPage().GetTotal() != 1 {
				t.Errorf("items of the %s = %v (total %d), want only %s", want.who, items.GetListingIds(), items.GetPage().GetTotal(), want.listing)
			}
			own := ok[*engagementv1.ListCollectionsResponse](t)(h.ListCollections(want.ctx, &engagementv1.ListCollectionsRequest{})).GetCollections()
			if len(own) != 1 || own[0].GetId() != want.collection || own[0].GetItemCount() != 1 {
				t.Errorf("collections of the %s = %v, want only their own with 1 item", want.who, own)
			}
		}
	})
}

type shelf struct {
	favorites, sellers, viewed []string
}

func assertShelf(t *testing.T, h *rpc.Handler, user string, want shelf) {
	t.Helper()
	ctx := member(user)
	check := func(what string, got []string, total int64, want []string) {
		t.Helper()
		got = slices.Sorted(slices.Values(got))
		if !slices.Equal(got, want) || total != int64(len(want)) {
			t.Errorf("%s of %s = %v (total %d), want %v", what, user, got, total, want)
		}
	}
	favorites := ok[*engagementv1.ListFavoritesResponse](t)(h.ListFavorites(ctx, &engagementv1.ListFavoritesRequest{}))
	check("favourites", favorites.GetListingIds(), favorites.GetPage().GetTotal(), want.favorites)
	sellers := ok[*engagementv1.ListFollowedSellersResponse](t)(h.ListFollowedSellers(ctx, &engagementv1.ListFollowedSellersRequest{}))
	check("followed sellers", sellers.GetSellerIds(), sellers.GetPage().GetTotal(), want.sellers)
	viewed := ok[*engagementv1.GetRecentlyViewedResponse](t)(h.GetRecentlyViewed(ctx, &engagementv1.GetRecentlyViewedRequest{}))
	check("viewing history", viewed.GetListingIds(), viewed.GetPage().GetTotal(), want.viewed)

	for _, listing := range []string{"L-a", "L-b", "L-shared"} {
		got := ok[*engagementv1.IsFavoriteResponse](t)(h.IsFavorite(ctx, &engagementv1.IsFavoriteRequest{ListingId: listing})).GetFavorite()
		if got != slices.Contains(want.favorites, listing) {
			t.Errorf("IsFavorite(%s) of %s = %v", listing, user, got)
		}
	}
	for _, seller := range []string{"S-a", "S-b", "S-shared"} {
		got := ok[*engagementv1.IsFollowingResponse](t)(h.IsFollowing(ctx, &engagementv1.IsFollowingRequest{SellerId: seller})).GetFollowing()
		if got != slices.Contains(want.sellers, seller) {
			t.Errorf("IsFollowing(%s) of %s = %v", seller, user, got)
		}
	}
}

func TestFavouritesFollowsAndHistoryBelongToOneUser(t *testing.T) {
	eachStore(t, func(t *testing.T, h *rpc.Handler) {
		for user, suffix := range map[string]string{"user-a": "a", "user-b": "b"} {
			ctx := member(user)
			for _, id := range []string{suffix, "shared"} {
				ok[*engagementv1.AddFavoriteResponse](t)(h.AddFavorite(ctx, &engagementv1.AddFavoriteRequest{ListingId: "L-" + id}))
				ok[*engagementv1.FollowSellerResponse](t)(h.FollowSeller(ctx, &engagementv1.FollowSellerRequest{SellerId: "S-" + id}))
				ok[*engagementv1.RecordViewResponse](t)(h.RecordView(ctx, &engagementv1.RecordViewRequest{ListingId: "L-" + id}))
			}
		}
		ownerShelf := shelf{
			favorites: []string{"L-a", "L-shared"},
			sellers:   []string{"S-a", "S-shared"},
			viewed:    []string{"L-a", "L-shared"},
		}
		assertShelf(t, h, "user-a", ownerShelf)
		assertShelf(t, h, "user-b", shelf{
			favorites: []string{"L-b", "L-shared"},
			sellers:   []string{"S-b", "S-shared"},
			viewed:    []string{"L-b", "L-shared"},
		})

		stranger := member("user-b")
		for _, id := range []string{"a", "shared"} {
			ok[*engagementv1.RemoveFavoriteResponse](t)(h.RemoveFavorite(stranger, &engagementv1.RemoveFavoriteRequest{ListingId: "L-" + id}))
			ok[*engagementv1.UnfollowSellerResponse](t)(h.UnfollowSeller(stranger, &engagementv1.UnfollowSellerRequest{SellerId: "S-" + id}))
		}
		assertShelf(t, h, "user-a", ownerShelf)
		assertShelf(t, h, "user-b", shelf{
			favorites: []string{"L-b"},
			sellers:   []string{"S-b"},
			viewed:    []string{"L-b", "L-shared"},
		})
	})
}
