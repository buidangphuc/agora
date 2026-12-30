package edge_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	listHeldPath    = "/platform.referral.v1.ReferralService/ListHeldRewards"
	resolveHeldPath = "/platform.referral.v1.ReferralService/ResolveHeldReward"
	listHeldBody    = `{"status":"REFERRAL_REWARD_STATUS_HELD","page":{"cursor":"20"}}`
	resolveHeldBody = `{"rewardId":"rwd-1","resolution":"REFERRAL_REWARD_RESOLUTION_VOID","note":"Tự mua"}`
)

type reviewUpstream struct {
	referralv1.ReferralServiceClient
	err             error
	lists, resolves atomic.Int64
	principal       atomic.Value
	listed          atomic.Pointer[referralv1.ListHeldRewardsRequest]
	resolved        atomic.Pointer[referralv1.ResolveHeldRewardRequest]
}

func (r *reviewUpstream) note(ctx context.Context) {
	md, _ := metadata.FromOutgoingContext(ctx)
	r.principal.Store(strings.Join(md.Get("x-principal-id"), ","))
}

func (r *reviewUpstream) ListHeldRewards(ctx context.Context, in *referralv1.ListHeldRewardsRequest, _ ...grpc.CallOption) (*referralv1.ListHeldRewardsResponse, error) {
	r.lists.Add(1)
	r.note(ctx)
	r.listed.Store(in)
	if r.err != nil {
		return nil, r.err
	}
	return &referralv1.ListHeldRewardsResponse{Rewards: []*referralv1.HeldReward{{RewardId: "rwd-1"}}}, nil
}

func (r *reviewUpstream) ResolveHeldReward(ctx context.Context, in *referralv1.ResolveHeldRewardRequest, _ ...grpc.CallOption) (*referralv1.ResolveHeldRewardResponse, error) {
	r.resolves.Add(1)
	r.note(ctx)
	r.resolved.Store(in)
	if r.err != nil {
		return nil, r.err
	}
	return &referralv1.ResolveHeldRewardResponse{Reward: &referralv1.HeldReward{RewardId: in.GetRewardId(), Resolution: in.GetResolution()}}, nil
}

func reviewEdge(t *testing.T, up *reviewUpstream) (func(path, body, auth string) (int, string), *cockpitFixture) {
	t.Helper()
	f := newCockpitFixture(t)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "kid-1",
			"n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.PublicKey.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	e := edge.NewEdge(token.NewVerifier(jwks.URL, time.Minute), []string{"listing.read"}, time.Second, 2, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Referral: up}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return func(path, body, auth string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}, f
}

func TestReferralReviewNeedsTheAdminScope(t *testing.T) {
	up := &reviewUpstream{}
	call, f := reviewEdge(t, up)
	buyer := f.token(t, "listing.read", "engagement:write", "promotion.admin")
	for path, body := range map[string]string{listHeldPath: listHeldBody, resolveHeldPath: resolveHeldBody} {
		if code, got := call(path, body, ""); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d %s, want 401", path, code, got)
		}
		if code, got := call(path, body, buyer); code != http.StatusForbidden {
			t.Errorf("buyer %s = %d %s, want 403", path, code, got)
		}
	}
	if n := up.lists.Load() + up.resolves.Load(); n != 0 {
		t.Fatalf("referral received %d calls, want 0", n)
	}
}

func TestReferralReviewForwardsTheAdminPrincipalOnce(t *testing.T) {
	up := &reviewUpstream{}
	call, f := reviewEdge(t, up)
	admin := f.token(t, "referral.view", "referral.decide")
	if code, body := call(listHeldPath, listHeldBody, admin); code != http.StatusOK || !strings.Contains(body, "rwd-1") {
		t.Fatalf("ListHeldRewards = %d %s, want 200 with the reward", code, body)
	}
	if in := up.listed.Load(); in.GetStatus() != referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_HELD || in.GetPage().GetCursor() != "20" || up.principal.Load() != "user-1" {
		t.Fatalf("referral got %v from %v, want the request of user-1 unchanged", in, up.principal.Load())
	}
	if code, body := call(resolveHeldPath, resolveHeldBody, admin); code != http.StatusOK || !strings.Contains(body, "REFERRAL_REWARD_RESOLUTION_VOID") {
		t.Fatalf("ResolveHeldReward = %d %s, want 200 with the decision", code, body)
	}
	if in := up.resolved.Load(); in.GetRewardId() != "rwd-1" || in.GetNote() != "Tự mua" || up.principal.Load() != "user-1" {
		t.Fatalf("referral got %v from %v, want the request of user-1 unchanged", in, up.principal.Load())
	}

	up.err = unavailable()
	up.resolves.Store(0)
	if code, body := call(resolveHeldPath, resolveHeldBody, admin); code != http.StatusServiceUnavailable {
		t.Fatalf("ResolveHeldReward = %d %s, want 503", code, body)
	}
	if n := up.resolves.Load(); n != 1 {
		t.Fatalf("a failed ResolveHeldReward reached referral %d times, want 1", n)
	}
}
