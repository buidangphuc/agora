package testkit

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredpanda "github.com/testcontainers/testcontainers-go/modules/redpanda"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
)

// requireDockerEnv makes the fixtures fail instead of skip when Docker is down.
const requireDockerEnv = "GO_SDK_REQUIRE_DOCKER"

const (
	postgresImage = "postgres:16-alpine@sha256:f2f98726820d0342055351c6e9d36e705f5bfffb3dd53ff556325114b08afb6d"
	redpandaImage = "redpandadata/redpanda:v24.3.1@sha256:f2f8bb89f1a0747cc6f86440cb3a0916e981e136e1d72392bab179f73492fb0f"
	kafkaPort     = "9092/tcp"
)

// Postgres starts a dedicated Postgres container for the test and returns its
// connection URL. The container is terminated when the test ends; if the process
// dies first, testcontainers' reaper (Ryuk) removes it, so do not disable Ryuk
// (TESTCONTAINERS_RYUK_DISABLED) on a shared machine.
// Without Docker the test is skipped, unless GO_SDK_REQUIRE_DOCKER is set, which makes it fail.
func Postgres(t testing.TB) string {
	t.Helper()
	_, url := startPostgres(t)
	return url
}

func startPostgres(t testing.TB) (*tcpostgres.PostgresContainer, string) {
	t.Helper()
	ctx := context.Background()

	requireDocker(t)

	ctr, err := tcpostgres.Run(ctx, postgresImage,
		tcpostgres.WithDatabase("test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies(),
		// The image restarts the server once after init, so the port is open before the
		// final server is ready: wait for the second ready log line as well.
		testcontainers.WithWaitStrategy(wait.ForAll(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		).WithDeadline(90*time.Second)),
	)
	if ctr != nil {
		t.Cleanup(func() {
			if err := testcontainers.TerminateContainer(ctr); err != nil {
				t.Logf("terminate postgres container: %v", err)
			}
		})
	}
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}

	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}
	waitPingable(t, url)
	return ctr, url
}

// Redpanda returns the Kafka seed broker address (host:port) of a dedicated broker for
// the test. With GO_SDK_REQUIRE_DOCKER set it is a single-node Redpanda container; else it
// is an in-process kfake cluster that needs no Docker. Either broker auto-creates topics,
// but franz-go clients must opt in with kgo.AllowAutoTopicCreation. The broker is stopped
// when the test ends.
func Redpanda(t testing.TB) (brokers string) {
	t.Helper()
	if os.Getenv(requireDockerEnv) == "" {
		return startFakeKafka(t)
	}
	return startRedpanda(t)
}

// RealRedpanda is Redpanda that is always a container, for tests that kfake cannot run.
// Docker handling matches Postgres.
func RealRedpanda(t testing.TB) (brokers string) {
	t.Helper()
	return startRedpanda(t)
}

func startFakeKafka(t testing.TB) string {
	t.Helper()
	cluster, err := kfake.NewCluster(
		kfake.NumBrokers(1),
		kfake.DefaultNumPartitions(1),
		kfake.AllowAutoTopicCreation(),
	)
	if err != nil {
		t.Fatalf("start fake kafka cluster: %v", err)
	}
	t.Cleanup(cluster.Close)
	return cluster.ListenAddrs()[0]
}

// RestartableBroker is a Redpanda container that a test can stop and start again.
type RestartableBroker struct {
	// Brokers is the seed address. It stays the same after a restart.
	Brokers string

	ctr *tcredpanda.Container
}

// RestartableRedpanda is Redpanda on a fixed host port, for tests of a broker
// outage. Topics, records and committed offsets survive Stop and Start.
func RestartableRedpanda(t testing.TB) *RestartableBroker {
	t.Helper()
	for attempt := 1; ; attempt++ {
		hostPort := strconv.Itoa(FreePort(t))
		ctr, err := runRedpanda(t, testcontainers.WithHostConfigModifier(func(c *container.HostConfig) {
			c.PortBindings = network.PortMap{network.MustParsePort(kafkaPort): {{HostPort: hostPort}}}
		}))
		if err == nil {
			return &RestartableBroker{Brokers: seedBroker(t, ctr), ctr: ctr}
		}
		if attempt == 5 || !hostPortTaken(err) {
			t.Fatalf("start redpanda container: %v", err)
		}
	}
}

func hostPortTaken(err error) bool {
	return strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "port is already allocated")
}

// Stop stops the broker process; clients then get connection errors.
func (b *RestartableBroker) Stop(t testing.TB) {
	t.Helper()
	grace := 10 * time.Second
	if err := b.ctr.Stop(context.Background(), &grace); err != nil {
		t.Fatalf("stop redpanda container: %v", err)
	}
}

// Start starts a stopped broker and waits until it accepts records.
func (b *RestartableBroker) Start(t testing.TB) {
	t.Helper()
	ctx := context.Background()
	if err := b.ctr.Start(ctx); err != nil {
		t.Fatalf("start redpanda container again: %v", err)
	}
	// The entrypoint of the testcontainers module waits for this line, which
	// Redpanda removes when it rewrites its configuration at the first start.
	code, _, err := b.ctr.Exec(ctx, []string{"sh", "-c", "echo '# Injected by testcontainers' >> /etc/redpanda/redpanda.yaml"})
	if err != nil || code != 0 {
		t.Fatalf("release the redpanda entrypoint: exit %d, %v", code, err)
	}
	waitProducible(t, b.Brokers)
}

func startRedpanda(t testing.TB) string {
	t.Helper()
	ctr, err := runRedpanda(t)
	if err != nil {
		t.Fatalf("start redpanda container: %v", err)
	}
	return seedBroker(t, ctr)
}

func runRedpanda(t testing.TB, opts ...testcontainers.ContainerCustomizer) (*tcredpanda.Container, error) {
	t.Helper()
	requireDocker(t)

	ctr, err := tcredpanda.Run(context.Background(), redpandaImage, append(opts, tcredpanda.WithAutoCreateTopics())...)
	if ctr != nil {
		t.Cleanup(func() {
			if err := testcontainers.TerminateContainer(ctr); err != nil {
				t.Logf("terminate redpanda container: %v", err)
			}
		})
	}
	return ctr, err
}

func seedBroker(t testing.TB, ctr *tcredpanda.Container) string {
	t.Helper()
	brokers, err := ctr.KafkaSeedBroker(context.Background())
	if err != nil {
		t.Fatalf("redpanda seed broker: %v", err)
	}
	waitProducible(t, brokers)
	return brokers
}

// waitPingable retries a connect and ping briefly, as a backstop for the window in
// which the server still answers "starting up".
func waitPingable(t testing.TB, url string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := ping(url)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("postgres not reachable: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func ping(url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	return conn.Close(ctx)
}

// waitProducible blocks until the broker leads a freshly auto-created topic.
// The container is "ready" before its first partition leader is elected, and a
// produce in that window fails with UNKNOWN_TOPIC_OR_PARTITION.
func waitProducible(t testing.TB, brokers string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		err := probeProduce(brokers)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("redpanda not producible: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// probeProduce uses a fresh client per attempt: a client that saw
// UNKNOWN_TOPIC_OR_PARTITION once can stay stuck on that topic.
func probeProduce(brokers string) error {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.AllowAutoTopicCreation())
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return client.ProduceSync(ctx, &kgo.Record{Topic: "testkit.ready"}).FirstErr()
}

// RequireDocker is for tests that start a container themselves. Without Docker the test
// is skipped, unless GO_SDK_REQUIRE_DOCKER is set, which makes it fail.
func RequireDocker(t testing.TB) {
	t.Helper()
	requireDocker(t)
}

func requireDocker(t testing.TB) {
	t.Helper()
	if err := dockerHealthy(context.Background()); err != nil {
		if os.Getenv(requireDockerEnv) == "" {
			t.Skipf("docker unavailable: %v", err)
		}
		t.Fatalf("docker unavailable and %s is set: %v", requireDockerEnv, err)
	}
}

func dockerHealthy(ctx context.Context) error {
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return err
	}
	defer p.Close()
	return p.Health(ctx)
}
