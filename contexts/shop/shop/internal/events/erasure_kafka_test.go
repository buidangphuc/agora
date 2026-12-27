package events_test

import (
	"context"
	"io"
	"net"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/app"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

type proxy struct {
	target string
	mu     sync.Mutex
	down   bool
	conns  []net.Conn
}

func (p *proxy) serve(l net.Listener) {
	for {
		in, err := l.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		out, err := net.Dial("tcp", p.target)
		if p.down || err != nil {
			p.mu.Unlock()
			_ = in.Close()
			continue
		}
		p.conns = append(p.conns, in, out)
		p.mu.Unlock()
		go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
		go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
	}
}

func (p *proxy) set(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
	if down {
		for _, c := range p.conns {
			_ = c.Close()
		}
		p.conns = nil
	}
}

const (
	usualRetryTime = 25 * time.Second
	longestOutage  = 365 * 24 * time.Hour
)

func TestAnErasureWaitsForTheDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	s, pool := openStore(t)
	id := uuid.NewString()
	if _, _, err := s.Create(ctx, shop.Shop{ID: id, OwnerID: "seller-1", Name: "A", Slug: shop.DefaultSlug(id),
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", Theme: shop.ThemeDefault}); err != nil {
		t.Fatal(err)
	}

	direct, err := url.Parse(pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	db := &proxy{target: direct.Host}
	go db.serve(listener)
	through := *direct
	through.Host = listener.Addr().String()

	brokers := testkit.Redpanda(t)
	port := testkit.FreePort(t)
	settings := config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: through.String(), MaxConns: 4},
		Kafka:    sdkconfig.Kafka{Brokers: brokers},
		Audit:    sdkconfig.Audit{Addr: "127.0.0.1:1"},
		Storage:  config.Storage{Endpoint: "127.0.0.1:1", Bucket: "shop-images"},
		Shop: config.Shop{
			EventsTopic: "shop.events", IdentityTopic: "identity.events",
			ErasureGroup: "shop.erasure", ErasureDLQTopic: "identity.events.shop.dlq",
		},
	}
	if budget := app.ErasureOptions(settings.Shop, nil).RetryBudget; budget < longestOutage {
		t.Fatalf("retry budget of an erasure = %v, want at least %v", budget, longestOutage)
	}
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- app.Run(runCtx, settings) }()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-done:
			t.Logf("app stopped: %v", err)
		case <-time.After(30 * time.Second):
		}
	})

	testkit.Eventually(t, 30*time.Second, func() bool {
		c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	})

	db.set(true)
	testkit.Produce(t, brokers, "identity.events", "seller-1", erasedRecord(t, "evt-1", "seller-1"))
	time.Sleep(usualRetryTime + 10*time.Second)
	if n := rows(t, pool, "shops"); n != 1 {
		t.Fatalf("shops while the database is away = %d, want 1", n)
	}
	db.set(false)
	testkit.Eventually(t, 90*time.Second, func() bool { return rows(t, pool, "shops") == 0 })

	dlq, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.ConsumeTopics("identity.events.shop.dlq"),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.AllowAutoTopicCreation())
	if err != nil {
		t.Fatal(err)
	}
	defer dlq.Close()
	wait, end := context.WithTimeout(ctx, 5*time.Second)
	defer end()
	if n := dlq.PollFetches(wait).NumRecords(); n != 0 {
		t.Errorf("dead letters = %d, want 0", n)
	}
}
