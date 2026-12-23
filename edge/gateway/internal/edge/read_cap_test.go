package edge_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
)

const unaryReadCap = 4194304

func refreshCall(t *testing.T, id *fakeRefreshIdentity, size int) error {
	t.Helper()
	e := edge.NewEdge(token.NewVerifier("http://127.0.0.1:1/jwks", time.Minute), []string{"listing.read"}, time.Second, 0, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: id}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	c := identityv1connect.NewAuthServiceClient(srv.Client(), srv.URL)
	_, err := c.RefreshSession(context.Background(), connect.NewRequest(&identityv1.RefreshSessionRequest{RefreshToken: tokenOfWireSize(size)}))
	return err
}

func tokenOfWireSize(size int) string {
	n := size
	for {
		m := &identityv1.RefreshSessionRequest{RefreshToken: strings.Repeat("a", n)}
		got := proto.Size(m)
		if got == size {
			return m.RefreshToken
		}
		n -= got - size
	}
}

func TestOversizedUnaryRequestRefusedBeforeUpstream(t *testing.T) {
	id := &fakeRefreshIdentity{}
	err := refreshCall(t, id, unaryReadCap+1)
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("got %v, want resource_exhausted", err)
	}
	if n := id.calls.Load(); n != 0 {
		t.Fatalf("upstream called %d times, want 0", n)
	}
}

func TestUnaryRequestAtCapIsForwarded(t *testing.T) {
	id := &fakeRefreshIdentity{}
	if err := refreshCall(t, id, unaryReadCap); err != nil {
		t.Fatalf("request of exactly the cap: %v, want forwarded", err)
	}
	if n := id.calls.Load(); n != 1 {
		t.Fatalf("upstream called %d times, want 1", n)
	}
}

func TestChatKeepsStreamMaxBytesWhileOthersGetDefaultCap(t *testing.T) {
	id := &fakeRefreshIdentity{}
	chat := &fakeAIChat{}
	e := edge.NewEdge(token.NewVerifier("http://127.0.0.1:1/jwks", time.Minute), []string{"listing.read"}, time.Second, 0, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: id, AIChat: chat}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)

	cc := chatv1connect.NewChatServiceClient(srv.Client(), srv.URL)
	st, err := cc.StreamChat(context.Background(), connect.NewRequest(&chatv1.StreamChatRequest{SessionId: "s", Message: strings.Repeat("a", 20000)}))
	if err == nil {
		for st.Receive() {
		}
		err = st.Err()
		_ = st.Close()
	}
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("chat call: %v, want resource_exhausted", err)
	}
	if n := chat.calls.Load(); n != 0 {
		t.Fatalf("chat upstream called %d times, want 0", n)
	}

	ac := identityv1connect.NewAuthServiceClient(srv.Client(), srv.URL)
	if _, err := ac.RefreshSession(context.Background(), connect.NewRequest(&identityv1.RefreshSessionRequest{RefreshToken: strings.Repeat("a", 20000)})); err != nil {
		t.Fatalf("other service with 20000 bytes: %v, want forwarded", err)
	}
}

func TestEveryServiceHandlerHasReadCap(t *testing.T) {
	e := edge.NewEdge(token.NewVerifier("http://127.0.0.1:1/jwks", time.Minute), []string{"listing.read"}, time.Second, 0, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)

	big := bytes.Repeat([]byte{0}, unaryReadCap+1)
	post := func(path string, body []byte) int {
		req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/proto")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	checked := 0
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(fd.Path()), "platform/") {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			sd := fd.Services().Get(i)
			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				if md.IsStreamingClient() || md.IsStreamingServer() {
					continue
				}
				path := "/" + string(sd.FullName()) + "/" + string(md.Name())
				if post(path, []byte{0xff}) == http.StatusNotFound {
					break
				}
				if got := post(path, big); got != http.StatusTooManyRequests {
					t.Errorf("%s: oversized request answered %d, want 429", path, got)
				}
				checked++
				break
			}
		}
		return true
	})
	if checked < 15 {
		t.Fatalf("only %d service handlers were probed", checked)
	}
}
