package app_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/app"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/config"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func settings(port int, url, brokers string) config.Settings {
	return config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: url, MaxConns: 5},
		Kafka:    sdkconfig.Kafka{Brokers: brokers},
		Outbox:   sdkconfig.Outbox{PollInterval: 100 * time.Millisecond, BatchSize: 10, ClaimLock: time.Minute},
		Audit:    sdkconfig.Audit{Addr: "127.0.0.1:1"},
		Logistics: config.Logistics{
			EventsTopic: "logistics.events", OrderTopic: "order.events", OrderGroup: "logistics.orders",
			OrderDLQTopic: "order.events.logistics.dlq", IdentityTopic: "identity.events",
			ErasureGroup: "logistics.erasure", ErasureDLQTopic: "identity.events.logistics.dlq", StuckAfter: time.Hour,
		},
	}
}

func TestRunFailsWhenDatabaseUnreachable(t *testing.T) {
	port := testkit.FreePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	err := app.Run(ctx, settings(port, "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "127.0.0.1:1"))
	if err == nil || !strings.Contains(err.Error(), "postgres") {
		t.Fatalf("Run = %v, want a postgres error", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("port %d was bound by the failed boot: %v", port, err)
	}
	_ = l.Close()
}

func TestRunNeedsBrokers(t *testing.T) {
	s := settings(testkit.FreePort(t), "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "")
	if err := app.Run(context.Background(), s); err == nil || !strings.Contains(err.Error(), "KAFKA_BROKERS") {
		t.Fatalf("Run = %v, want an error naming KAFKA_BROKERS", err)
	}
}

func envelope(t *testing.T, id, eventType string, payload proto.Message) []byte {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: id, Type: eventType, Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestAShippedOrderBecomesAParcelThatIsAnnounced(t *testing.T) {
	brokers := testkit.Redpanda(t)
	url := testkit.MigratedDB(t).App
	port := testkit.FreePort(t)
	shipped := envelope(t, "evt-1", "platform.order.v1.OrderShipped", &orderv1.OrderShipped{
		OrderId: "o-1", BuyerId: "b-1", SellerId: "s-1", ShopId: "sh-1", TrackingCode: "CC0000000001",
		FromProvince: identityv1.Province_PROVINCE_HA_NOI, ToProvince: identityv1.Province_PROVINCE_HA_NOI,
		Currency: "VND", PromisedAt: timestamppb.Now(),
	})
	testkit.Produce(t, brokers, "order.events", "o-1", shipped)
	testkit.Produce(t, brokers, "order.events", "o-1", shipped)
	testkit.Produce(t, brokers, "identity.events", "b-1",
		envelope(t, "evt-2", "platform.identity.v1.UserErased", &identityv1.UserErased{UserId: "b-1"}))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, settings(port, url, brokers)) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run = %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("app did not stop")
		}
	})

	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	wait, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if resp, err := testkit.WaitServing(wait, conn); err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("health = %v, %v", resp.GetStatus(), err)
	}

	records := testkit.ReadAll(t, brokers, "logistics.events", 1, 30*time.Second)
	if len(records) != 1 || string(records[0].Key) != "o-1" {
		t.Fatalf("records = %v", records)
	}
}
