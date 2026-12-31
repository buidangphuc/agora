package edge_test

import (
	"net/http"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var staffOrderProcedures = map[string]string{
	"platform.order.v1.OrderService/ListOrdersForStaff":   staffperm.OrderView,
	"platform.order.v1.OrderService/ListReturnsForStaff":  staffperm.ReturnView,
	"platform.order.v1.OrderService/ForceFailSaga":        staffperm.OrderForceCancel,
	"platform.order.v1.OrderService/ListSellerCodFlags":   staffperm.CodFlagView,
	"platform.order.v1.OrderService/ResolveSellerCodFlag": staffperm.CodFlagDecide,
	"platform.order.v1.OrderService/CloseCashClaim":       staffperm.ReturnDecide,
	"platform.order.v1.OrderService/GetDeliveryDetails":   staffperm.ShipmentView,
}

func TestOrderProceduresNeedTheirPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	members := []string{
		staffperm.OrderView, staffperm.OrderEdit, staffperm.OrderForceCancel, staffperm.ReturnView,
		staffperm.ReturnDecide, staffperm.CodFlagView, staffperm.CodFlagDecide,
		staffperm.ShipmentView, staffperm.ShipmentEdit,
	}
	for method, permission := range staffOrderProcedures {
		for _, held := range members {
			scopes := []string{"listing.read", held}
			if held == permission {
				requireForwarded(t, call, method, held, scopes)
			} else {
				requireRefused(t, call, method, held, scopes, http.StatusForbidden)
			}
		}
		requireRefused(t, call, method, "seller", []string{"listing.read", "listing.write"}, http.StatusForbidden)
		requireRefused(t, call, method, "old admin scopes", []string{"admin", "order.admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}
