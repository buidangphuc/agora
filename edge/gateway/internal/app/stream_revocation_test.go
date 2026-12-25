package app

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type holdingChat struct {
	chatv1.UnimplementedChatServiceServer
	ended chan struct{}
}

func (h *holdingChat) StreamChat(_ *chatv1.StreamChatRequest, stream grpc.ServerStreamingServer[chatv1.StreamChatResponse]) error {
	if err := stream.Send(&chatv1.StreamChatResponse{}); err != nil {
		return err
	}
	<-stream.Context().Done()
	close(h.ended)
	return stream.Context().Err()
}

func TestRevocationEventEndsOpenStreams(t *testing.T) {
	const within = 4 * time.Second
	brokers := sharedBroker(t)
	topic := identityTopic(t)
	createTopic(t, brokers, topic)
	jwks := newJWKSStub(t)
	ai := &holdingChat{ended: make(chan struct{})}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream := grpc.NewServer()
	chatv1.RegisterChatServiceServer(upstream, ai)
	go func() { _ = upstream.Serve(lis) }()
	t.Cleanup(upstream.Stop)
	g := startGateway(t, map[string]string{
		"KAFKA_BROKERS": brokers, "IDENTITY_EVENTS_TOPIC": topic, "JWKS_URL": jwks.url(),
		"UPSTREAM_AI_ADDR": lis.Addr().String(), "STREAM_REVOCATION_CHECK_SECONDS": "1",
	})
	waitReady(t, g, 20*time.Second)

	t.Run("chat", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		req := connect.NewRequest(&chatv1.StreamChatRequest{SessionId: "s-1", Message: "hi"})
		req.Header().Set("Authorization", "Bearer "+jwks.mint(t, "sid-chat"))
		stream, err := chatv1connect.NewChatServiceClient(http.DefaultClient, g.url()).StreamChat(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		defer stream.Close()
		if !stream.Receive() {
			t.Fatalf("the stream did not open: %v", stream.Err())
		}
		revoked := time.Now()
		testkit.Produce(t, brokers, topic, "sid-chat", revocationEnvelope(t, "sid-chat"))
		for stream.Receive() {
		}
		if got := connect.CodeOf(stream.Err()); got != connect.CodeUnauthenticated {
			t.Errorf("the stream ended with %v, want unauthenticated", stream.Err())
		}
		if took := time.Since(revoked); took > within {
			t.Errorf("the stream ended %v after the event, want within %v", took, within)
		}
		select {
		case <-ai.ended:
		case <-time.After(within):
			t.Error("the upstream call is still open")
		}
	})

	t.Run("sse", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.url()+"/api/events/live?room=user:user-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+jwks.mint(t, "sid-sse"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body := bufio.NewReader(resp.Body)
		if line, err := body.ReadString('\n'); err != nil || line != "event: connected\n" {
			t.Fatalf("the connection did not open: %d %q %v", resp.StatusCode, line, err)
		}
		revoked := time.Now()
		testkit.Produce(t, brokers, topic, "sid-sse", revocationEnvelope(t, "sid-sse"))
		rest, err := io.ReadAll(body)
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("the connection was not closed cleanly: %v", err)
		}
		if took := time.Since(revoked); took > within {
			t.Errorf("the connection closed %v after the event, want within %v", took, within)
		}
		if want := "event: unauthenticated\ndata: {\"code\":\"unauthenticated\",\"reason\":\"session_revoked\"}\n\n"; !strings.HasSuffix(string(rest), want) {
			t.Errorf("the connection ended with %q, want %q", rest, want)
		}
	})
}
