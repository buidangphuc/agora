package rpc_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	addrCaller = "u-addr-caller"
	addrOwner  = "u-addr-owner"
)

type addressBooks struct {
	pool         *pgxpool.Pool
	handler      *rpc.AddressHandler
	ownerDefault string
	ownerSecond  string
}

func newAddressBooks(t *testing.T) addressBooks {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(ctx, dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	b := addressBooks{pool: pool, handler: rpc.NewAddressHandler(store.NewPostgresAddressRepository(pool), nil)}
	for _, id := range []string{addrCaller, addrOwner} {
		if _, err := pool.Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $1, 'hash')`, id); err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
	b.create(t, addrCaller, "1 Trang Tien", true)
	b.ownerDefault = b.create(t, addrOwner, "2 Le Loi", true)
	b.ownerSecond = b.create(t, addrOwner, "3 Le Loi", false)
	return b
}

func asUser(id string) context.Context {
	return withPrincipal(context.Background(), userPrincipal(id))
}

func (b addressBooks) create(t *testing.T, user, street string, isDefault bool) string {
	t.Helper()
	res, err := b.handler.CreateAddress(asUser(user), &identityv1.CreateAddressRequest{
		RecipientName: "Recipient", Phone: "0912345678", Street: street, Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", IsDefault: isDefault,
	})
	if err != nil {
		t.Fatalf("CreateAddress: %v", err)
	}
	return res.GetAddress().GetId()
}

func (b addressBooks) rows(t *testing.T, user string) string {
	t.Helper()
	var out string
	if err := b.pool.QueryRow(context.Background(),
		`SELECT COALESCE(string_agg(a::text, E'\n' ORDER BY a.id), '') FROM user_addresses a WHERE a.user_id = $1`, user).Scan(&out); err != nil {
		t.Fatalf("read address rows: %v", err)
	}
	return out
}

func (b addressBooks) refusesAndChangesNothing(t *testing.T, call func(ctx context.Context) (any, bool, error)) {
	t.Helper()
	callerBefore, ownerBefore := b.rows(t, addrCaller), b.rows(t, addrOwner)
	res, empty, err := call(asUser(addrCaller))
	if status.Code(err) != codes.NotFound {
		t.Errorf("call with another user's address id = %v, want NotFound", err)
	}
	if !empty {
		t.Errorf("refused call returned a response: %v", res)
	}
	if got := b.rows(t, addrOwner); got != ownerBefore {
		t.Errorf("the owner's rows changed:\nbefore %s\nafter  %s", ownerBefore, got)
	}
	if got := b.rows(t, addrCaller); got != callerBefore {
		t.Errorf("the caller's rows changed:\nbefore %s\nafter  %s", callerBefore, got)
	}
	if t.Failed() {
		return
	}
	if _, _, err := call(asUser(addrOwner)); err != nil {
		t.Fatalf("the owner's own call failed: %v", err)
	}
	if b.rows(t, addrOwner) == ownerBefore {
		t.Fatal("the owner's own call changed nothing, so the probe proves nothing")
	}
}

func TestUpdateAddressOfAnotherUserIsNotFoundAndChangesNothing(t *testing.T) {
	b := newAddressBooks(t)
	b.refusesAndChangesNothing(t, func(ctx context.Context) (any, bool, error) {
		res, err := b.handler.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{
			Id: b.ownerSecond, RecipientName: "Changed", Phone: "0987654321", Street: "9 Kim Ma", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", IsDefault: true,
		})
		return res, res == nil, err
	})
}

func TestDeleteAddressOfAnotherUserIsNotFoundAndKeepsTheRow(t *testing.T) {
	b := newAddressBooks(t)
	b.refusesAndChangesNothing(t, func(ctx context.Context) (any, bool, error) {
		res, err := b.handler.DeleteAddress(ctx, &identityv1.DeleteAddressRequest{Id: b.ownerDefault})
		return res, res == nil, err
	})
}

func TestSetDefaultAddressOfAnotherUserIsNotFoundAndReturnsNoAddress(t *testing.T) {
	b := newAddressBooks(t)
	b.refusesAndChangesNothing(t, func(ctx context.Context) (any, bool, error) {
		res, err := b.handler.SetDefaultAddress(ctx, &identityv1.SetDefaultAddressRequest{Id: b.ownerSecond})
		return res, res == nil, err
	})
}
