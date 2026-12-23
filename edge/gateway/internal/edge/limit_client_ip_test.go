package edge_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
)

type limitFixture struct {
	srv  *httptest.Server
	key  *rsa.PrivateKey
	id   *fakeRefreshIdentity
	chat *fakeAIChat
}

func newLimitFixture(t *testing.T, trusted bool, burst int) *limitFixture {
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
	f := &limitFixture{key: key, id: &fakeRefreshIdentity{}, chat: &fakeAIChat{}}
	e := edge.NewEdge(token.NewVerifier(jwks.URL, time.Minute), []string{"listing.read"}, time.Second, 2, 0.0001, burst)
	if trusted {
		tp, err := edge.ParseTrustedProxies("127.0.0.1", nil)
		if err != nil {
			t.Fatal(err)
		}
		e.WithTrustedProxies(tp)
	}
	f.srv = httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: f.id, AIChat: f.chat}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *limitFixture) refresh(xff, auth string) error {
	c := identityv1connect.NewAuthServiceClient(f.srv.Client(), f.srv.URL)
	req := refreshReq()
	if xff != "" {
		req.Header().Set("X-Forwarded-For", xff)
	}
	if auth != "" {
		req.Header().Set("Authorization", auth)
	}
	_, err := c.RefreshSession(context.Background(), req)
	return err
}

func (f *limitFixture) stream(xff string) error {
	c := chatv1connect.NewChatServiceClient(f.srv.Client(), f.srv.URL)
	req := connect.NewRequest(&chatv1.StreamChatRequest{SessionId: "s", Message: "hi"})
	if xff != "" {
		req.Header().Set("X-Forwarded-For", xff)
	}
	st, err := c.StreamChat(context.Background(), req)
	if err != nil {
		return err
	}
	defer st.Close()
	for st.Receive() {
	}
	return st.Err()
}

func TestAnonymousUnaryLimitKeyedByForwardedClientIP(t *testing.T) {
	f := newLimitFixture(t, true, 40)
	for i := 1; i <= 40; i++ {
		if err := f.refresh("203.0.113.9", ""); err != nil {
			t.Fatalf("A call %d: %v, want forwarded", i, err)
		}
	}
	if code := connect.CodeOf(f.refresh("203.0.113.9", "")); code != connect.CodeResourceExhausted {
		t.Fatalf("A call 41: %v, want resource_exhausted", code)
	}
	if err := f.refresh("203.0.113.10", ""); err != nil {
		t.Fatalf("B call: %v, want forwarded", err)
	}
}

func TestAnonymousStreamLimitKeyedByForwardedClientIP(t *testing.T) {
	f := newLimitFixture(t, true, 3)
	var exhausted int
	for i := 0; i < 6; i++ {
		if connect.CodeOf(f.stream("203.0.113.9")) == connect.CodeResourceExhausted {
			exhausted++
		}
	}
	if exhausted == 0 {
		t.Fatal("no stream of client A was rate limited")
	}
	if err := f.stream("203.0.113.10"); err != nil {
		t.Fatalf("B stream: %v, want served", err)
	}
}

func TestAnonymousLimitIgnoresForwardedForFromUntrustedPeer(t *testing.T) {
	f := newLimitFixture(t, false, 40)
	for i := 1; i <= 40; i++ {
		xff := fmt.Sprintf("203.0.113.%d", i)
		if err := f.refresh(xff, ""); err != nil {
			t.Fatalf("call %d: %v, want forwarded", i, err)
		}
	}
	if code := connect.CodeOf(f.refresh("198.51.100.7", "")); code != connect.CodeResourceExhausted {
		t.Fatalf("call 41: %v, want resource_exhausted", code)
	}
}

func TestAnonymousLimitFallsBackToPeerWithoutForwardedFor(t *testing.T) {
	f := newLimitFixture(t, true, 40)
	for i := 1; i <= 40; i++ {
		if err := f.refresh("", ""); err != nil {
			t.Fatalf("call %d: %v, want forwarded", i, err)
		}
	}
	if code := connect.CodeOf(f.refresh("", "")); code != connect.CodeResourceExhausted {
		t.Fatalf("call 41: %v, want resource_exhausted", code)
	}
}

func TestAuthenticatedLimitKeyedByUserNotIP(t *testing.T) {
	f := newLimitFixture(t, true, 3)
	u1 := "Bearer " + mintSubject(t, f.key, "user-1")
	u2 := "Bearer " + mintSubject(t, f.key, "user-2")
	for i, xff := range []string{"203.0.113.9", "203.0.113.10", "203.0.113.9"} {
		if err := f.refresh(xff, u1); err != nil {
			t.Fatalf("user 1 call %d: %v, want forwarded", i+1, err)
		}
	}
	if code := connect.CodeOf(f.refresh("203.0.113.11", u1)); code != connect.CodeResourceExhausted {
		t.Fatalf("user 1 call 4 from a fresh IP: %v, want resource_exhausted", code)
	}
	if err := f.refresh("203.0.113.9", u2); err != nil {
		t.Fatalf("user 2: %v, want forwarded", err)
	}
}

func mintSubject(t *testing.T, key *rsa.PrivateKey, sub string) string {
	t.Helper()
	claims := &token.Claims{
		Type:   "user",
		Scopes: []string{"order.read", "search:read"},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "kid-1"
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
