package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/config"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
)

const (
	timeScale = 6000
	outage    = 6 * consume.DefaultRetryBudget / timeScale
)

type faulty struct {
	next  events.ParcelCreator
	fault func(p parcel.Parcel) error
}

func (f faulty) Create(ctx context.Context, eventID string, p parcel.Parcel) (bool, error) {
	if err := f.fault(p); err != nil {
		return false, fmt.Errorf("store parcel: %w", err)
	}
	return f.next.Create(ctx, eventID, p)
}

func scaled(o consume.Options) consume.Options {
	if o.RetryBudget == 0 && o.MaxAttempts == 0 {
		o.RetryBudget = consume.DefaultRetryBudget
	}
	o.RetryBudget /= timeScale
	o.BaseBackoff, o.MaxBackoff = 5*time.Millisecond, 10*time.Millisecond
	return o
}

func shippedRecord(t *testing.T, orderID, code, shopID string) []byte {
	t.Helper()
	body, err := proto.Marshal(&orderv1.OrderShipped{
		OrderId: orderID, BuyerId: "b-1", SellerId: "s-1", ShopId: shopID, TrackingCode: code,
		FromProvince: identityv1.Province_PROVINCE_HA_NOI, ToProvince: identityv1.Province_PROVINCE_HA_NOI,
		Currency: "VND",
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-" + orderID, Type: "platform.order.v1.OrderShipped", Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

type orderRig struct {
	brokers, topic, dlq string
	pool                *pgxpool.Pool
}

func startOrderConsumer(t *testing.T, fault func(parcel.Parcel) error, produce func(send func(value []byte))) orderRig {
	t.Helper()
	brokers := testkit.Redpanda(t)
	pool, err := postgres.Open(context.Background(), sdkconfig.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	suffix := uuid.NewString()
	rig := orderRig{brokers: brokers, topic: "order.events." + suffix, dlq: "order.events.logistics.dlq." + suffix, pool: pool}
	produce(func(value []byte) { testkit.Produce(t, brokers, rig.topic, "o", value) })

	kafka := sdkconfig.Kafka{Brokers: brokers}
	producer, err := kafkax.NewProducer(kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(producer.Close)

	logger := slog.New(slog.DiscardHandler)
	var stack lifecycle.Stack
	handler := events.NewOrderConsumer(faulty{next: store.NewPostgres(pool), fault: fault}, logger)
	orders, err := consumer(kafka, &stack, producer, "logistics.orders."+suffix, rig.topic, handler.Handle,
		scaled(orderOptions(config.Logistics{OrderDLQTopic: rig.dlq}, logger)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- orders.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run = %v", err)
		}
		_ = stack.Close(context.Background())
	})
	return rig
}

func (r orderRig) waitForParcel(t *testing.T, orderID string) {
	t.Helper()
	testkit.Eventually(t, 30*time.Second, func() bool {
		var n int
		err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM parcels WHERE order_id = $1`, orderID).Scan(&n)
		return err == nil && n == 1
	})
}

func (r orderRig) parked(t *testing.T, n int) []*kgo.Record {
	t.Helper()
	return testkit.ReadAll(t, r.brokers, r.dlq, n, 30*time.Second)
}

func TestAShippedOrderWaitsOutALongOutage(t *testing.T) {
	var mu sync.Mutex
	var first time.Time
	down := func(parcel.Parcel) error {
		mu.Lock()
		defer mu.Unlock()
		if first.IsZero() {
			first = time.Now()
		}
		if time.Since(first) < outage {
			return errors.New("database is down")
		}
		return nil
	}
	rig := startOrderConsumer(t, down, func(send func([]byte)) {
		send(shippedRecord(t, "o-half", "CC0000000001", ""))
		send(shippedRecord(t, "o-late", "CC0000000002", "sh-1"))
	})

	rig.waitForParcel(t, "o-late")
	if parked := rig.parked(t, 1); len(parked) != 1 || string(parked[0].Value) != string(shippedRecord(t, "o-half", "CC0000000001", "")) {
		t.Fatalf("dead letters = %d records, want only the half-filled event", len(parked))
	}
}

func TestABadShippedOrderDoesNotStopTheNextOne(t *testing.T) {
	poison := func(p parcel.Parcel) error {
		switch p.OrderID {
		case "o-data":
			return &pgconn.PgError{Code: "22008", Message: "date/time field value out of range"}
		case "o-constraint":
			return &pgconn.PgError{Code: "23514", Message: "check constraint violated"}
		case "o-size":
			return &pgconn.PgError{Code: "54000", Message: "index row size exceeds btree maximum"}
		}
		return nil
	}
	rig := startOrderConsumer(t, poison, func(send func([]byte)) {
		send(shippedRecord(t, "o-data", "CC0000000001", "sh-1"))
		send(shippedRecord(t, "o-constraint", "CC0000000002", "sh-1"))
		send(shippedRecord(t, "o-size", "CC0000000003", "sh-1"))
		send(shippedRecord(t, "o-good", "CC0000000004", "sh-1"))
	})

	rig.waitForParcel(t, "o-good")
	parked := rig.parked(t, 3)
	for i, want := range [][]byte{
		shippedRecord(t, "o-data", "CC0000000001", "sh-1"),
		shippedRecord(t, "o-constraint", "CC0000000002", "sh-1"),
		shippedRecord(t, "o-size", "CC0000000003", "sh-1"),
	} {
		if string(parked[i].Value) != string(want) {
			t.Fatalf("dead letter %d is not the refused event", i)
		}
	}
}
