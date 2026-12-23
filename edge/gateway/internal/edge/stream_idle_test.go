package edge_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
)

const idleLimit = 200 * time.Millisecond

type pacedChat struct {
	chatv1.ChatServiceClient
	gaps      []time.Duration
	stall     bool
	cancelled atomic.Bool
}

type pacedUp struct {
	grpc.ClientStream
	ctx  context.Context
	chat *pacedChat
	sent int
}

func (c *pacedChat) StreamChat(ctx context.Context, _ *chatv1.StreamChatRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[chatv1.StreamChatResponse], error) {
	return &pacedUp{ctx: ctx, chat: c}, nil
}

func (s *pacedUp) Recv() (*chatv1.StreamChatResponse, error) {
	if s.ctx.Err() != nil {
		return nil, s.cancelled()
	}
	if s.sent == len(s.chat.gaps) {
		if !s.chat.stall {
			return nil, io.EOF
		}
		<-s.ctx.Done()
		return nil, s.cancelled()
	}
	select {
	case <-time.After(s.chat.gaps[s.sent]):
		s.sent++
		return &chatv1.StreamChatResponse{Delta: "x"}, nil
	case <-s.ctx.Done():
		return nil, s.cancelled()
	}
}

func (s *pacedUp) cancelled() error {
	s.chat.cancelled.Store(true)
	return s.ctx.Err()
}

func idleMux(chat *pacedChat) http.Handler {
	e := edge.NewEdge(token.NewVerifier("http://127.0.0.1:1/jwks", time.Minute), []string{"listing.read"}, time.Second, 0, 1000, 1000).
		WithStreamIdleTimeout(idleLimit)
	return edge.NewMux(&upstream.Clients{AIChat: chat}, e, noPub{}, edge.CockpitConfig{}, slog.New(slog.DiscardHandler))
}

func readStream(t *testing.T, chat *pacedChat) (int, error) {
	t.Helper()
	srv := httptest.NewServer(idleMux(chat))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	st, err := chatv1connect.NewChatServiceClient(srv.Client(), srv.URL).
		StreamChat(ctx, connect.NewRequest(&chatv1.StreamChatRequest{SessionId: "s", Message: "hi"}))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	deltas := 0
	for st.Receive() {
		deltas++
	}
	return deltas, st.Err()
}

func TestStalledStreamEndsWithDeadlineExceeded(t *testing.T) {
	for name, gaps := range map[string][]time.Duration{
		"before the first delta": nil,
		"after one delta":        {0},
	} {
		t.Run(name, func(t *testing.T) {
			chat := &pacedChat{gaps: gaps, stall: true}
			start := time.Now()
			deltas, err := readStream(t, chat)
			took := time.Since(start)
			if connect.CodeOf(err) != connect.CodeDeadlineExceeded || deltas != len(gaps) || took > 10*idleLimit {
				t.Fatalf("%d deltas then %v after %v, want %d then deadline_exceeded near %v", deltas, err, took, len(gaps), idleLimit)
			}
			if !chat.cancelled.Load() {
				t.Fatal("the upstream call was not cancelled")
			}
		})
	}
}

func TestSteadyStreamLongerThanTheIdleLimitCompletes(t *testing.T) {
	chat := &pacedChat{}
	for range 10 {
		chat.gaps = append(chat.gaps, idleLimit/5)
	}
	deltas, err := readStream(t, chat)
	if err != nil || deltas != len(chat.gaps) {
		t.Fatalf("%d deltas then %v, want all %d", deltas, err, len(chat.gaps))
	}
}

type slowWriter struct {
	*httptest.ResponseRecorder
}

func (w slowWriter) Write(b []byte) (int, error) {
	time.Sleep(2 * idleLimit)
	return w.ResponseRecorder.Write(b)
}

func TestSlowReaderIsNotCutByTheIdleLimit(t *testing.T) {
	chat := &pacedChat{gaps: []time.Duration{0, 0}}
	msg := []byte(`{"sessionId":"s","message":"hi"}`)
	body := binary.BigEndian.AppendUint32([]byte{0}, uint32(len(msg)))
	req := httptest.NewRequest(http.MethodPost, chatv1connect.ChatServiceStreamChatProcedure, bytes.NewReader(append(body, msg...)))
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	w := slowWriter{httptest.NewRecorder()}
	idleMux(chat).ServeHTTP(w, req)
	out := w.Body.String()
	if strings.Count(out, `"delta":"x"`) != 2 || strings.Contains(out, `"error"`) {
		t.Fatalf("stream = %q, want two deltas and no error", out)
	}
	if chat.cancelled.Load() {
		t.Fatal("the upstream call was cancelled while the client was reading")
	}
}
