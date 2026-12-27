package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

const (
	scopeRead   = "shop.read"
	scopeWrite  = "shop.write"
	scopeImport = "shop.import"
	importer    = "service-listing"
)

var errNotAllowed = status.Error(codes.PermissionDenied, "not allowed")

func canManage(p auth.Principal, s shop.Shop) bool {
	return p.Type == auth.TypeUser && p.ID == s.OwnerID
}

func isStaff(p auth.Principal, permission string) bool {
	return p.Type == auth.TypeUser && p.HasScope(permission)
}

func seesPrivate(p auth.Principal, s shop.Shop) bool {
	return canManage(p, s) || isStaff(p, staffperm.ShopView)
}

func requireUser(ctx context.Context, scope string) (auth.Principal, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !p.HasScope(scope) {
		return auth.Principal{}, errNotAllowed
	}
	return p, nil
}
