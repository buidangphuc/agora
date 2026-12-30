package edge_test

import (
	"bufio"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

type roomCall struct {
	threadID  string
	pageSize  int32
	principal string
	requestID string
}

type roomChat struct {
	chatv1.ChatServiceClient
	participants map[string][]string
	err          error

	mu    sync.Mutex
	calls []roomCall
}

func (c *roomChat) GetThreadMessages(ctx context.Context, in *chatv1.GetThreadMessagesRequest, _ ...grpc.CallOption) (*chatv1.GetThreadMessagesResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	first := func(key string) string {
		if v := md.Get(key); len(v) == 1 {
			return v[0]
		}
		return ""
	}
	call := roomCall{
		threadID:  in.GetThreadId(),
		pageSize:  int32(in.GetPage().GetPageSize()),
		principal: first("x-principal-id"),
		requestID: first("x-request-id"),
	}
	c.mu.Lock()
	c.calls = append(c.calls, call)
	c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	members, ok := c.participants[call.threadID]
	if !ok {
		return nil, status.Error(codes.NotFound, "thread not found")
	}
	if !slices.Contains(members, call.principal) {
		return nil, status.Error(codes.PermissionDenied, "unauthorized to access this thread")
	}
	return &chatv1.GetThreadMessagesResponse{Messages: []*chatv1.ChatMessage{{Content: "secret text"}}}, nil
}

func (c *roomChat) seen() []roomCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

func chatRoomMux(f *cockpitFixture, chat *roomChat) http.Handler {
	return edge.NewMux(&upstream.Clients{Chat: chat}, f.edge, noPub{}, edge.CockpitConfig{}, slog.New(slog.DiscardHandler))
}

func TestSSEChatRoomAsksChatOnceAsTheCaller(t *testing.T) {
	f := newCockpitFixture(t)
	buyer := f.tokenFor(t, "b1", "user", "listing.read")
	seller := f.tokenFor(t, "s1", "user", "listing.read")
	for name, tc := range map[string]struct {
		mod  func(*http.Request)
		want string
	}{
		"header": {bearer(buyer), "b1"},
		"cookie": {func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: seller}) }, "s1"},
	} {
		t.Run(name, func(t *testing.T) {
			chat := &roomChat{participants: map[string][]string{"t1": {"b1", "s1"}}}
			code, body, _ := sse(chatRoomMux(f, chat), "chat:t1", func(r *http.Request) {
				tc.mod(r)
				r.Header.Set("X-Request-Id", "room-req-1")
				r.Header.Set("X-Principal-Id", "s-spoofed")
			})
			if code != http.StatusOK || !strings.Contains(body, "event: connected") {
				t.Fatalf("status %d body %q, want an open room", code, body)
			}
			if strings.Contains(body, "secret text") {
				t.Fatalf("the thread content reached the stream: %q", body)
			}
			want := []roomCall{{threadID: "t1", pageSize: 1, principal: tc.want, requestID: "room-req-1"}}
			if got := chat.seen(); !slices.Equal(got, want) {
				t.Fatalf("chat calls = %+v, want %+v", got, want)
			}
		})
	}
}

func TestSSEChatRoomRefusalDoesNotTellWhetherTheThreadExists(t *testing.T) {
	f := newCockpitFixture(t)
	h := chatRoomMux(f, &roomChat{participants: map[string][]string{"t1": {"b1", "s1"}}})
	stranger := bearer(f.tokenFor(t, "x1", "user", "listing.read"))
	foreignCode, foreign, _ := sse(h, "chat:t1", stranger)
	unknownCode, unknown, _ := sse(h, "chat:nope", stranger)
	if foreignCode != http.StatusForbidden || unknownCode != http.StatusForbidden {
		t.Fatalf("status of another pair's thread %d, of an unknown one %d, want 403 for both", foreignCode, unknownCode)
	}
	if foreign != unknown {
		t.Fatalf("bodies differ: %q and %q", foreign, unknown)
	}
}

func TestSSEChatRoomFailsClosedWhenChatIsDown(t *testing.T) {
	f := newCockpitFixture(t)
	buyer := bearer(f.tokenFor(t, "b1", "user", "listing.read"))
	for _, code := range []codes.Code{codes.Unavailable, codes.DeadlineExceeded, codes.Internal} {
		chat := &roomChat{err: status.Error(code, "dial tcp 10.0.0.7:50057: refused")}
		got, body, _ := sse(chatRoomMux(f, chat), "chat:down-"+code.String(), buyer)
		if got != http.StatusServiceUnavailable {
			t.Errorf("%v: status %d body %q, want 503", code, got, body)
		}
		if strings.Contains(body, "10.0.0.7") || strings.Contains(body, "connected") {
			t.Errorf("%v: body %q", code, body)
		}
	}
}

func TestSSERoomsMakeNoChatCallPerEvent(t *testing.T) {
	f := newCockpitFixture(t)
	chat := &roomChat{participants: map[string][]string{"per-event": {"b1", "s1"}}}
	srv := httptest.NewServer(chatRoomMux(f, chat))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events/live?room=chat:per-event", nil)
	if err != nil {
		t.Fatal(err)
	}
	bearer(f.tokenFor(t, "b1", "user", "listing.read"))(req)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := bufio.NewScanner(resp.Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if strings.Contains(lines.Text(), want) {
				return
			}
		}
		t.Fatalf("the stream ended before %q: %v", want, lines.Err())
	}
	next("event: connected")
	for range 100 {
		edge.GlobalBroker.Broadcast("chat:per-event", "message", 1)
		next(`"event":"message"`)
	}
	if got := len(chat.seen()); got != 1 {
		t.Fatalf("chat calls after one open and 100 events = %d, want 1", got)
	}
}

func TestSSEOtherRoomsNeverAskChat(t *testing.T) {
	f := newCockpitFixture(t)
	chat := &roomChat{}
	h := chatRoomMux(f, chat)
	user := bearer(f.tokenFor(t, "u1", "user", "listing.read"))
	admin := bearer(f.tokenFor(t, "a1", "user", "insight.view"))
	for _, tc := range []struct {
		room string
		mod  func(*http.Request)
		want int
	}{
		{"global", user, 200},
		{"listing:42", user, 200},
		{"user:u1", user, 200},
		{"ops:orders", admin, 200},
		{"chat:t1", nil, 401},
		{"chat:t1", bearer("garbage"), 401},
		{"chat:", user, 403},
	} {
		if code, body, _ := sse(h, tc.room, tc.mod); code != tc.want {
			t.Errorf("%s: status %d body %q, want %d", tc.room, code, body, tc.want)
		}
	}
	if got := chat.seen(); len(got) != 0 {
		t.Fatalf("chat calls = %+v, want none", got)
	}
}
