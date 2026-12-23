package edge

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

type sseEdgeLogBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *sseEdgeLogBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *sseEdgeLogBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type sseEdgeFixture struct {
	srv  *httptest.Server
	key  *rsa.PrivateKey
	logs *sseEdgeLogBuf
	chat *failingChat
}

type failingChat struct {
	chatv1.ChatServiceClient
	err atomic.Value
}

func (c *failingChat) GetThreadMessages(context.Context, *chatv1.GetThreadMessagesRequest, ...grpc.CallOption) (*chatv1.GetThreadMessagesResponse, error) {
	err, _ := c.err.Load().(error)
	return &chatv1.GetThreadMessagesResponse{}, err
}

func newSSEEdgeFixture(t *testing.T, burst int) *sseEdgeFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "kid-1",
			"n": enc(key.N.Bytes()),
			"e": enc(big.NewInt(int64(key.PublicKey.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	f := &sseEdgeFixture{key: key, logs: &sseEdgeLogBuf{}, chat: &failingChat{}}
	e := NewEdge(token.NewVerifier(jwks.URL, time.Minute), []string{"listing.read"}, time.Second, 0, 0.0001, burst)
	logger := slog.New(slog.NewJSONHandler(f.logs, nil))
	f.srv = httptest.NewServer(NewMux(&upstream.Clients{Chat: f.chat}, e, nil, CockpitConfig{}, logger))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *sseEdgeFixture) mint(t *testing.T, sub string) string {
	t.Helper()
	claims := &token.Claims{
		Type:   "user",
		Scopes: []string{"order.read"},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "kid-1"
	s, err := tok.SignedString(f.key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *sseEdgeFixture) open(ctx context.Context, t *testing.T, room string, mod func(*http.Request)) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.srv.URL+"/api/events/live?room="+room, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mod != nil {
		mod(req)
	}
	resp, err := f.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func sseSubscribers(room string) int {
	GlobalBroker.mu.RLock()
	defer GlobalBroker.mu.RUnlock()
	return len(GlobalBroker.clients[room])
}

func sseHasRoom(room string) bool {
	GlobalBroker.mu.RLock()
	defer GlobalBroker.mu.RUnlock()
	_, ok := GlobalBroker.clients[room]
	return ok
}

func sseWaitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSSEOpenIsRateLimitedPerClientIP(t *testing.T) {
	f := newSSEEdgeFixture(t, 40)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	served, refused := 0, 0
	for i := 0; i < 60; i++ {
		resp := f.open(ctx, t, "global", nil)
		switch resp.StatusCode {
		case http.StatusOK:
			served++
		case http.StatusTooManyRequests:
			refused++
		default:
			t.Fatalf("open %d: status %d", i+1, resp.StatusCode)
		}
	}
	if served != 40 || refused != 20 {
		t.Fatalf("served %d refused %d, want 40 and 20", served, refused)
	}
	sseWaitFor(t, "40 subscriptions", func() bool { return sseSubscribers("global") == 40 })
	if n := sseSubscribers("global"); n != 40 {
		t.Fatalf("subscribers = %d, want 40", n)
	}
	cancel()
	sseWaitFor(t, "subscriptions released", func() bool { return sseSubscribers("global") == 0 })
}

func TestSSERefusedOpenCreatesNoRoom(t *testing.T) {
	f := newSSEEdgeFixture(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if resp := f.open(ctx, t, "global", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("first open status %d", resp.StatusCode)
	}
	room := "listing:never-seen-before"
	if resp := f.open(ctx, t, room, nil); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second open status %d, want 429", resp.StatusCode)
	}
	if sseHasRoom(room) {
		t.Fatal("a refused open left a room behind")
	}
}

func TestSSERefusedChatRoomIsNeverCreated(t *testing.T) {
	f := newSSEEdgeFixture(t, 40)
	f.chat.err.Store(status.Error(codes.Unavailable, "down"))
	tok := f.mint(t, "user-1")
	auth := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
	if resp := f.open(t.Context(), t, "chat:no-room-left", auth); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d while chat is down, want 503", resp.StatusCode)
	}
	if sseHasRoom("chat:no-room-left") {
		t.Fatal("a refused open left a room behind")
	}
}

func TestSSEChatRoomFailureLogsTheUpstreamCode(t *testing.T) {
	f := newSSEEdgeFixture(t, 40)
	tok := f.mint(t, "raw-user-7")
	open := func(rid string, err error) string {
		t.Helper()
		f.chat.err.Store(err)
		before := len(f.logs.String())
		resp := f.open(t.Context(), t, "chat:raw-thread-7", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+tok)
			r.Header.Set("X-Request-Id", rid)
		})
		_, _ = io.Copy(io.Discard, resp.Body)
		sseWaitFor(t, "the edge.request line", func() bool {
			return strings.Contains(f.logs.String()[before:], `"msg":"edge.request"`)
		})
		return f.logs.String()[before:]
	}
	for code, want := range map[codes.Code]string{
		codes.Internal:         "internal",
		codes.Unauthenticated:  "unauthenticated",
		codes.DeadlineExceeded: "deadline_exceeded",
	} {
		out := open("room-"+want, status.Error(code, "raw-thread-7 of raw-user-7"))
		var line map[string]any
		for raw := range strings.Lines(out) {
			if strings.Contains(raw, `"msg":"edge.upstream_error"`) {
				if err := json.Unmarshal([]byte(raw), &line); err != nil {
					t.Fatal(err)
				}
			}
		}
		if line["code"] != want || line["request_id"] != "room-"+want || line["method"] != "/api/events/live" {
			t.Errorf("%v: upstream error line = %v, want code %q with the request id", code, line, want)
		}
		if strings.Contains(out, "raw-thread-7") || strings.Contains(out, "raw-user-7") {
			t.Errorf("%v: a raw id reached the log:\n%s", code, out)
		}
	}
	if out := open("room-refused", status.Error(codes.PermissionDenied, "no")); strings.Contains(out, "edge.upstream_error") {
		t.Errorf("a refusal is logged as an upstream error:\n%s", out)
	}
}

func TestSSEWritesOneEdgeRequestLineAtClose(t *testing.T) {
	f := newSSEEdgeFixture(t, 40)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	resp := f.open(ctx, t, "global", func(r *http.Request) { r.Header.Set("X-Request-Id", "sse-req-1") })
	if got := resp.Header.Get("X-Request-Id"); got != "sse-req-1" {
		t.Fatalf("X-Request-Id = %q", got)
	}
	if strings.Contains(f.logs.String(), `"msg":"edge.request"`) {
		t.Fatalf("edge.request written before the connection closed:\n%s", f.logs.String())
	}
	cancel()
	sseWaitFor(t, "the edge.request line", func() bool { return strings.Contains(f.logs.String(), `"msg":"edge.request"`) })
	time.Sleep(100 * time.Millisecond)
	out := f.logs.String()
	if n := strings.Count(out, `"msg":"edge.request"`); n != 1 {
		t.Fatalf("edge.request lines = %d, want 1:\n%s", n, out)
	}
	if !strings.Contains(out, `"request_id":"sse-req-1"`) {
		t.Fatalf("line lacks the request id:\n%s", out)
	}
}

func TestSSEStillFlushesThroughEdgeWrapper(t *testing.T) {
	f := newSSEEdgeFixture(t, 40)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	resp := f.open(ctx, t, "global", nil)
	sc := bufio.NewScanner(resp.Body)
	sseWaitFor(t, "the subscription", func() bool { return sseSubscribers("global") == 1 })
	GlobalBroker.Broadcast("global", "price", map[string]string{"k": "v"})
	got := make(chan string, 1)
	go func() {
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") && strings.Contains(sc.Text(), `"event":"price"`) {
				got <- sc.Text()
				return
			}
		}
	}()
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Fatal("the event was not flushed while the connection stayed open")
	}
}

func TestSSEPublicRoomsAndRoomAuthorizationUnchanged(t *testing.T) {
	f := newSSEEdgeFixture(t, 1000)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if resp := f.open(ctx, t, "user:someone-else", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous user room status %d, want 401", resp.StatusCode)
	}
	tok := f.mint(t, "user-1")
	if resp := f.open(ctx, t, "user:someone-else", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("other user's room status %d, want 403", resp.StatusCode)
	}
	if resp := f.open(ctx, t, "listing:abc", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("public listing room status %d, want 200", resp.StatusCode)
	}
	if resp := f.open(ctx, t, "user:user-1", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }); resp.StatusCode != http.StatusOK {
		t.Fatalf("own room status %d, want 200", resp.StatusCode)
	}
}
