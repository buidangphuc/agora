package app_test

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/app"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/config"
)

const (
	closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"
	deadBroker        = "127.0.0.1:1"
	healthWindow      = healthx.DefaultInterval + 1*time.Second
)

func migratedURL(t *testing.T) string {
	t.Helper()
	return testkit.MigratedDB(t).App
}

func dial(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func countRows(t *testing.T, url, from string) int {
	t.Helper()
	var n int
	if err := dial(t, url).QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", from, err)
	}
	return n
}

func assertNothingMigrated(t *testing.T, ownerURL string) {
	t.Helper()
	if n := countRows(t, ownerURL, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"); n != 0 {
		t.Errorf("tables after boot = %d, want 0; the service must not migrate", n)
	}
	if n := countRows(t, ownerURL, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations rows after boot = %d, want 0; the service must not migrate", n)
	}
}

func notifSettings(port int, url, brokers string) config.Settings {
	return config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: url},
		Kafka:    sdkconfig.Kafka{Brokers: brokers},
		Notification: config.Notification{
			ShopAddr:             "127.0.0.1:1",
			IdentityAddr:         "127.0.0.1:1",
			LowStockThreshold:    5,
			ListingTopic:         "listing.events",
			ListingDLQTopic:      "listing.events.dlq",
			ListingConsumerGroup: "notification.listing",
			ChatTopic:            "chat.events",
			ChatDLQTopic:         "chat.events.dlq",
			ChatConsumerGroup:    "notification.chat",
			OrderTopic:           "order.events",
			OrderDLQTopic:        "order.events.dlq",
			OrderConsumerGroup:   "notification.order",
			ParcelTopic:          "logistics.events",
			ParcelDLQTopic:       "logistics.events.notification.dlq",
			ParcelConsumerGroup:  "notification.parcel",
			PaymentTopic:         "payment.events",
			PaymentDLQTopic:      "payment.events.notification.dlq",
			PaymentConsumerGroup: "notification.payment",
			MailConsumerGroup:    "notification.account-mail",
			BuyerAppURL:          "http://localhost:3000",
		},
	}
}

type running struct {
	conn   *grpc.ClientConn
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

func start(t *testing.T, s config.Settings) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{cancel: cancel, done: make(chan struct{})}
	go func() { r.err = app.Run(ctx, s); close(r.done) }()
	var err error
	r.conn, err = grpc.NewClient("127.0.0.1:"+strconv.Itoa(s.Port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = r.conn.Close()
		cancel()
		select {
		case <-r.done:
		case <-time.After(20 * time.Second):
			t.Error("app did not stop")
		}
	})
	return r
}

func waitServing(t *testing.T, r *running) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := testkit.WaitServing(ctx, r.conn)
	if err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		select {
		case <-r.done:
			t.Fatalf("app exited before serving: %v", r.err)
		default:
		}
		t.Fatalf("health = %v, %v, want SERVING", resp.GetStatus(), err)
	}
}

func healthStatus(r *running, service string) grpc_health_v1.HealthCheckResponse_ServingStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := grpc_health_v1.NewHealthClient(r.conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: service})
	if err != nil {
		return grpc_health_v1.HealthCheckResponse_UNKNOWN
	}
	return resp.GetStatus()
}

func asUser(ctx context.Context, id string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "x-principal-id", id, "x-principal-type", "user")
}

func assertPortFree(t *testing.T, port int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("port %d was bound by the failed boot: %v", port, err)
	}
	_ = l.Close()
}

func setDatabaseAvailable(t *testing.T, url string, available bool) {
	t.Helper()
	target, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	admin, err := pgx.Connect(context.Background(), testkit.SharedPostgres(t))
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()
	qs := []string{"ALTER DATABASE " + target.Database + " ALLOW_CONNECTIONS " + strconv.FormatBool(available)}
	if !available {
		qs = append(qs, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '"+target.Database+"'")
	}
	for _, q := range qs {
		if _, err := admin.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}
