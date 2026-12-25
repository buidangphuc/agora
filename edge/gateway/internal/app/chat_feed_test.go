package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type participantChat struct {
	chatv1.UnimplementedChatServiceServer
}

func (participantChat) GetThreadMessages(context.Context, *chatv1.GetThreadMessagesRequest) (*chatv1.GetThreadMessagesResponse, error) {
	return &chatv1.GetThreadMessagesResponse{}, nil
}

func startChatUpstream(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	chatv1.RegisterChatServiceServer(srv, participantChat{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

func chatEvent(t *testing.T, thread, id string) []byte {
	t.Helper()
	payload, err := proto.Marshal(&chatv1.ChatMessage{Id: id, ThreadId: thread, SenderId: "user-2", RecipientId: "user-1", Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e-" + id, Type: "platform.chat.v1.ChatMessage", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func openRoom(t *testing.T, g *gateway, token, thread string) *bufio.Reader {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.url()+"/api/events/live?room=chat:"+thread, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	body := bufio.NewReader(resp.Body)
	if line, err := body.ReadString('\n'); err != nil || line != "event: connected\n" {
		t.Fatalf("the room did not open: %d %q %v", resp.StatusCode, line, err)
	}
	if _, err := body.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestChatEventReachesTheOpenRoom(t *testing.T) {
	brokers := sharedBroker(t)
	identity, chat := identityTopic(t), "chat.events."+t.Name()
	createTopic(t, brokers, identity)
	createTopic(t, brokers, chat)
	jwks := newJWKSStub(t)
	g := startGateway(t, map[string]string{
		"KAFKA_BROKERS": brokers, "IDENTITY_EVENTS_TOPIC": identity, "CHAT_EVENTS_TOPIC": chat,
		"JWKS_URL": jwks.url(), "UPSTREAM_CHAT_ADDR": startChatUpstream(t),
	})
	waitReady(t, g, 20*time.Second)
	body := openRoom(t, g, jwks.mint(t, "sid-room"), "t-room")

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(300 * time.Millisecond):
				testkit.Produce(t, brokers, chat, "t-other", chatEvent(t, "t-other", fmt.Sprintf("other-%d", i)))
				testkit.Produce(t, brokers, chat, "t-room", chatEvent(t, "t-room", fmt.Sprintf("m-%d", i)))
			}
		}
	}()
	defer func() { close(stop); <-stopped }()

	for {
		line, err := body.ReadString('\n')
		if err != nil {
			t.Fatalf("no hint arrived: %v", err)
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var got struct {
			Event string
			Room  string
			Data  map[string]string
		}
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		if got.Event != "chat.message" || got.Room != "chat:t-room" || len(got.Data) != 1 || !strings.HasPrefix(got.Data["message_id"], "m-") {
			t.Fatalf("event = %+v, want a chat.message of the room with the message id only", got)
		}
		return
	}
}

func TestBrokerOutageKeepsReadinessAndRooms(t *testing.T) {
	broker := testkit.RestartableRedpanda(t)
	identity, chat := identityTopic(t), "chat.events."+t.Name()
	createTopic(t, broker.Brokers, identity)
	createTopic(t, broker.Brokers, chat)
	jwks := newJWKSStub(t)
	g := startGateway(t, map[string]string{
		"KAFKA_BROKERS": broker.Brokers, "IDENTITY_EVENTS_TOPIC": identity, "CHAT_EVENTS_TOPIC": chat,
		"JWKS_URL": jwks.url(), "UPSTREAM_CHAT_ADDR": startChatUpstream(t),
	})
	waitReady(t, g, 20*time.Second)

	broker.Stop(t)
	holdsFor(t, 6*time.Second, 500*time.Millisecond, func() error {
		if st, err := checkOnce(t, g.addr(), ""); err != nil || st != serving {
			return fmt.Errorf("readiness = %v, %w; want SERVING", st, err)
		}
		return nil
	})
	openRoom(t, g, jwks.mint(t, "sid-outage"), "t-room")
}
