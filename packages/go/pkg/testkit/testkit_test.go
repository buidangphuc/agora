package testkit_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestPostgresFixtureIsReachable(t *testing.T) {
	url := testkit.Postgres(t)

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	var one int
	if err := conn.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("SELECT 1 = %d, err %v", one, err)
	}
}

func TestRedpandaFixtureIsReachable(t *testing.T) {
	brokers := testkit.Redpanda(t)

	client, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	defer client.Close()
	if err := client.Ping(context.Background()); err != nil {
		t.Fatalf("ping %s: %v", brokers, err)
	}
}

func TestRestartableRedpandaKeepsItsAddressAndRecords(t *testing.T) {
	broker := testkit.RestartableRedpanda(t)
	testkit.Produce(t, broker.Brokers, "restart.events", "k", []byte("before"))
	client, err := kgo.NewClient(kgo.SeedBrokers(broker.Brokers))
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	defer client.Close()

	broker.Stop(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx); err == nil {
		t.Fatal("a stopped broker answered a ping")
	}

	broker.Start(t)
	testkit.Produce(t, broker.Brokers, "restart.events", "k", []byte("after"))
	got := testkit.ReadAll(t, broker.Brokers, "restart.events", 2, 30*time.Second)
	if string(got[0].Value) != "before" || string(got[1].Value) != "after" {
		t.Fatalf("records after the restart = %q, %q", got[0].Value, got[1].Value)
	}
}

func TestWaitServingWaitsForTheFirstPassingProbe(t *testing.T) {
	srv := grpc.NewServer()
	state := health.NewServer()
	state.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	grpc_health_v1.RegisterHealthServer(srv, state)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	short, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := testkit.WaitServing(short, conn); err == nil {
		t.Fatal("WaitServing returned nil while the service is NOT_SERVING")
	}
	time.AfterFunc(100*time.Millisecond, func() { state.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING) })
	long, cancelLong := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelLong()
	if resp, err := testkit.WaitServing(long, conn); err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("WaitServing = %v, %v, want SERVING", resp.GetStatus(), err)
	}
}
