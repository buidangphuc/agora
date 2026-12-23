package edge_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
)

type fakeChangePasswordIdentity struct {
	identityv1.AuthServiceClient
	calls atomic.Int32
	user  atomic.Value
}

func (f *fakeChangePasswordIdentity) ChangePassword(ctx context.Context, _ *identityv1.ChangePasswordRequest, _ ...grpc.CallOption) (*identityv1.ChangePasswordResponse, error) {
	f.calls.Add(1)
	md, _ := metadata.FromOutgoingContext(ctx)
	if v := md.Get("x-principal-id"); len(v) > 0 {
		f.user.Store(v[0])
	}
	return &identityv1.ChangePasswordResponse{}, nil
}

func newChangePasswordClient(t *testing.T, id *fakeChangePasswordIdentity) (identityv1connect.AuthServiceClient, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "kid-1",
			"n": b64(key.N.Bytes()),
			"e": b64(big.NewInt(int64(key.PublicKey.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	e := edge.NewEdge(token.NewVerifier(jwks.URL, time.Minute), []string{"listing.read"}, time.Second, 2, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: id}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return identityv1connect.NewAuthServiceClient(srv.Client(), srv.URL), key
}

func TestChangePasswordNeedsAToken_LR15(t *testing.T) {
	id := &fakeChangePasswordIdentity{}
	c, _ := newChangePasswordClient(t, id)
	_, err := c.ChangePassword(context.Background(), connect.NewRequest(&identityv1.ChangePasswordRequest{}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("got %v, want unauthenticated", err)
	}
	if n := id.calls.Load(); n != 0 {
		t.Fatalf("identity calls = %d, want 0", n)
	}
}

func TestChangePasswordForwardsAForcedChangeToken_LR15(t *testing.T) {
	id := &fakeChangePasswordIdentity{}
	c, key := newChangePasswordClient(t, id)
	claims := &token.Claims{
		Type:   "user",
		Scopes: []string{},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "labeler-1",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "kid-1"
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	req := connect.NewRequest(&identityv1.ChangePasswordRequest{})
	req.Header().Set("Authorization", "Bearer "+s)
	if _, err := c.ChangePassword(context.Background(), req); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if n := id.calls.Load(); n != 1 {
		t.Fatalf("identity calls = %d, want exactly 1", n)
	}
	if got, _ := id.user.Load().(string); got != "labeler-1" {
		t.Fatalf("forwarded principal = %q, want labeler-1", got)
	}
}
