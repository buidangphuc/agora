package edge_test

import (
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
)

func TestEveryRPCCarriesOnlyThePrincipalOfTheVerifiedToken(t *testing.T) {
	forged := map[string]string{
		"X-Principal-Id":     "user-b",
		"X-Principal-Type":   "service",
		"X-Principal-Scopes": "forged.scope",
		"X-Principal-Sid":    "sid-forged",
	}
	key, verifier := jwksVerifier(t)
	tokenOfA := (&cockpitFixture{key: key}).tokenFor(t, "user-a", "user", "admin", "promotion.admin", "insight.view", "audit.view", "referral.view", "referral.decide", "plan.view", "voucher.view", "voucher.edit", "campaign.view", "campaign.edit", "staff.manage", "shop.view", "shop.suspend", "eval.label", "eval.admin", "ai:use", "order.view", "return.view", "return.decide", "order.force_cancel", "cod_flag.view", "cod_flag.decide", "kyc.view", "kyc.open_document", "kyc.decide", "user.view", "user.set_status", "payout.view", "payout.decide", "wallet.view", "wallet.adjust", "refund.view", "refund.decide", "xu.view", "moderation.view", "moderation.decide", "report.view", "report.decide", "review.view", "review.hide", "dispute.view", "dispute.decide", "shipment.view", "shipment.edit")
	signedIn := maps.Clone(forged)
	signedIn["Authorization"] = "Bearer " + tokenOfA

	for _, caller := range []struct {
		name          string
		header        map[string]string
		id, typ       string
		scopes        string
		mayBeRejected bool
	}{
		{"signed in", signedIn, "user-a", "user", "admin,promotion.admin,insight.view,audit.view,referral.view,referral.decide,plan.view,voucher.view,voucher.edit,campaign.view,campaign.edit,staff.manage,shop.view,shop.suspend,eval.label,eval.admin,ai:use,order.view,return.view,return.decide,order.force_cancel,cod_flag.view,cod_flag.decide,kyc.view,kyc.open_document,kyc.decide,user.view,user.set_status,payout.view,payout.decide,wallet.view,wallet.adjust,refund.view,refund.decide,xu.view,moderation.view,moderation.decide,report.view,report.decide,review.view,review.hide,dispute.view,dispute.decide,shipment.view,shipment.edit", false},
		{"anonymous", forged, "anonymous", "anonymous", "listing.read,search:read", true},
	} {
		t.Run(caller.name, func(t *testing.T) {
			down, clients := newDownUpstream(t)
			e := edge.NewEdge(verifier, []string{"listing.read", "search:read"}, 30*time.Second, 0, 100000, 100000)
			srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
			t.Cleanup(srv.Close)

			forwarded := 0
			for _, rpc := range contractMethods() {
				method := rpcPath(rpc)
				code, body := postEmptyRequest(t, srv, rpc, caller.header)
				if !routedAtTheEdge(code) {
					continue
				}
				if down.callsTo(method) == 0 {
					if !caller.mayBeRejected || code != http.StatusUnauthorized {
						t.Errorf("%s answered %d %s without an upstream call", method, code, body)
					}
					continue
				}
				forwarded++
				md := down.metadataOf(method)
				for header, want := range map[string][]string{
					"x-principal-id":     {caller.id},
					"x-principal-type":   {caller.typ},
					"x-principal-scopes": {caller.scopes},
					"x-principal-sid":    nil,
				} {
					if got := md.Get(header); !slices.Equal(got, want) {
						t.Errorf("%s: upstream got %s = %q, want %q", method, header, got, want)
					}
				}
			}
			if forwarded == 0 {
				t.Fatal("no RPC reached the upstream")
			}
		})
	}
}
