package edge_test

import (
	"net/http"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var financeProcedures = map[string]string{
	"platform.order.v1.OrderService/RetryUndoBooking":            staffperm.RefundDecide,
	"platform.payment.v1.PaymentService/ListPayouts":             staffperm.PayoutView,
	"platform.payment.v1.PaymentService/ResolvePayout":           staffperm.PayoutDecide,
	"platform.payment.v1.PaymentService/ListProviderRefunds":     staffperm.RefundView,
	"platform.payment.v1.PaymentService/ResolveProviderRefund":   staffperm.RefundDecide,
	"platform.promotion.v1.XuService/GetXuLiability":             staffperm.XuView,
	"platform.payment.v1.PaymentService/CreateAdjustment":        staffperm.WalletAdjust,
	"platform.payment.v1.PaymentService/ListAdjustments":         staffperm.WalletAdjust,
	"platform.payment.v1.PaymentService/ListReconciliationItems": staffperm.WalletAdjust,
	"platform.payment.v1.PaymentService/ListSellerDebts":         staffperm.WalletView,
}

func TestFinanceCallsNeedTheirPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	members := []string{
		staffperm.PayoutView, staffperm.PayoutDecide, staffperm.RefundView, staffperm.RefundDecide, staffperm.XuView,
		staffperm.WalletView, staffperm.WalletAdjust,
	}
	for method, permission := range financeProcedures {
		for _, held := range members {
			scopes := []string{"listing.read", held}
			if held == permission {
				requireForwarded(t, call, method, held, scopes)
			} else {
				requireRefused(t, call, method, held, scopes, http.StatusForbidden)
			}
		}
		requireRefused(t, call, method, "admin and promotion.admin", []string{"admin", "promotion.admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}
