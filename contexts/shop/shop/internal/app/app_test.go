package app_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/app"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
)

func settings(port int, url string) config.Settings {
	return config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: url},
		Kafka:    sdkconfig.Kafka{Brokers: "127.0.0.1:1"},
		Audit:    sdkconfig.Audit{Addr: "127.0.0.1:1"},
		Storage:  config.Storage{Endpoint: "127.0.0.1:1", Bucket: "shop-images"},
		Shop: config.Shop{
			EventsTopic: "shop.events", IdentityTopic: "identity.events",
			ErasureGroup: "shop.erasure", ErasureDLQTopic: "identity.events.shop.dlq",
		},
	}
}

func TestRunFailsWhenDatabaseUnreachable(t *testing.T) {
	port := testkit.FreePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := app.Run(ctx, settings(port, "postgres://u:p@127.0.0.1:1/db?sslmode=disable")); err == nil || !strings.Contains(err.Error(), "postgres") {
		t.Fatalf("Run = %v, want a postgres error", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("port %d was bound by the failed boot: %v", port, err)
	}
	_ = l.Close()
}

func TestRunNeedsBrokers(t *testing.T) {
	s := settings(testkit.FreePort(t), "postgres://u:p@127.0.0.1:1/db?sslmode=disable")
	s.Kafka = sdkconfig.Kafka{}
	if err := app.Run(context.Background(), s); err == nil || !strings.Contains(err.Error(), "KAFKA_BROKERS") {
		t.Fatalf("Run = %v, want an error naming KAFKA_BROKERS", err)
	}
}
