package edge_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
)

var staffProcedures = []string{
	"platform.identity.v1.StaffService/CreateStaff",
	"platform.identity.v1.StaffService/ListStaff",
	"platform.identity.v1.StaffService/SetStaffGroups",
	"platform.identity.v1.StaffService/CreateStaffGroup",
	"platform.identity.v1.StaffService/ListStaffGroups",
	"platform.identity.v1.StaffService/GetStaff",
	"platform.identity.v1.StaffService/UpdateStaffGroup",
	"platform.identity.v1.StaffService/ArchiveStaffGroup",
	"platform.identity.v1.StaffService/EndStaff",
	"platform.identity.v1.StaffService/RestoreStaff",
	"platform.identity.v1.StaffService/ResetStaffPassword",
	"platform.identity.v1.StaffService/SetOwner",
}

var staffPromotionProcedures = map[string]string{
	"platform.promotion.v1.VoucherService/DeactivateVoucher": "voucher.edit",
	"platform.promotion.v1.VoucherService/UpdateVoucher":     "voucher.edit",
	"platform.promotion.v1.VoucherService/DeleteVoucher":     "voucher.edit",
	"platform.promotion.v1.FlashSaleService/ListCampaigns":   "campaign.view",
	"platform.promotion.v1.FlashSaleService/CancelCampaign":  "campaign.edit",
	"platform.promotion.v1.FlashSaleService/UpdateCampaign":  "campaign.edit",
}

type edgeCall func(t *testing.T, method string, scopes []string) (int, int)

func edgeWithCountingUpstream(t *testing.T) edgeCall {
	t.Helper()
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	e := edge.NewEdge(verifier, nil, 30*time.Second, 0, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return func(t *testing.T, method string, scopes []string) (int, int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/"+method, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if scopes != nil {
			req.Header.Set("Authorization", "Bearer "+(&cockpitFixture{key: key}).token(t, scopes...))
		}
		before := down.callsTo(method)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode, down.callsTo(method) - before
	}
}

func requireForwarded(t *testing.T, call edgeCall, method, who string, scopes []string) {
	t.Helper()
	if code, calls := call(t, method, scopes); calls != 1 {
		t.Errorf("%s by %s = %d with %d upstream calls, want one", method, who, code, calls)
	}
}

func requireRefused(t *testing.T, call edgeCall, method, who string, scopes []string, want int) {
	t.Helper()
	if code, calls := call(t, method, scopes); code != want || calls != 0 {
		t.Errorf("%s by %s = %d with %d upstream calls, want %d with none", method, who, code, calls, want)
	}
}

func TestPromotionProceduresNeedTheirStaffPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	members := map[string][]string{
		"voucher member":  {"listing.read", "voucher.view", "voucher.edit"},
		"campaign member": {"listing.read", "campaign.view", "campaign.edit"},
	}
	for method, permission := range staffPromotionProcedures {
		for who, scopes := range members {
			if slices.Contains(scopes, permission) {
				requireForwarded(t, call, method, who, scopes)
			} else {
				requireRefused(t, call, method, who, scopes, http.StatusForbidden)
			}
		}
	}
}

func TestOldAdminScopesOpenNoPromotionProcedure(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	for method := range staffPromotionProcedures {
		requireRefused(t, call, method, "old admin scopes", []string{"listing.write", "admin", "promotion.admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}

func TestStaffProceduresNeedStaffManage(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	for _, method := range staffProcedures {
		requireForwarded(t, call, method, "owner", []string{"admin", "staff.manage"})
		requireRefused(t, call, method, "voucher member", []string{"listing.read", "voucher.view", "voucher.edit"}, http.StatusForbidden)
		requireRefused(t, call, method, "admin without staff.manage", []string{"admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}
