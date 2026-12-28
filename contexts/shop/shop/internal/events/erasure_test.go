package events_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/objects"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/rpc"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

const (
	minioImage = "cgr.dev/chainguard/minio:latest@sha256:cee9a8e35885e93f14b3cb32960e5017aff74e2adfb52ba87c65003b0163886b"
	bucket     = "shop-images"
	png        = "\x89PNG banner"
)

func startStorage(t *testing.T) *objects.Minio {
	t.Helper()
	ctx := t.Context()
	compose, err := os.ReadFile("../../../../../infra/compose/services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	client := regexp.MustCompile(`\n  kyc-minio-init:\n    image: (\S+)`).FindStringSubmatch(string(compose))
	if client == nil {
		t.Fatal("no storage client image in infra/compose/services.yaml")
	}
	testkit.RequireDocker(t)
	run := func(req testcontainers.ContainerRequest) testcontainers.Container {
		t.Helper()
		ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
		testcontainers.CleanupContainer(t, ctr)
		if err != nil {
			t.Fatalf("start %s: %v", req.Image, err)
		}
		return ctr
	}
	net, err := network.New(ctx)
	testcontainers.CleanupNetwork(t, net)
	if err != nil {
		t.Fatal(err)
	}
	server := run(testcontainers.ContainerRequest{
		Image: minioImage, Cmd: []string{"server", "/data"}, ExposedPorts: []string{"9000/tcp"},
		Env:      map[string]string{"MINIO_ROOT_USER": "minioadmin", "MINIO_ROOT_PASSWORD": "minioadmin"},
		Networks: []string{net.Name}, NetworkAliases: map[string][]string{net.Name: {"minio"}},
		WaitingFor: wait.ForHTTP("/minio/health/ready").WithPort("9000/tcp").WithStartupTimeout(90 * time.Second),
	})
	policy := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::shop-images/*"]}]}`
	job := run(testcontainers.ContainerRequest{
		Image: client[1],
		Entrypoint: []string{"/bin/sh", "-c", "mc alias set local http://minio:9000 minioadmin minioadmin && mc mb local/shop-images && " +
			"echo '" + policy + "' > /tmp/p.json && mc anonymous set-json /tmp/p.json local/shop-images"},
		Env: map[string]string{"MC_CONFIG_DIR": "/tmp/.mc"}, Networks: []string{net.Name},
		WaitingFor: wait.ForExit().WithExitTimeout(60 * time.Second),
	})
	state, err := job.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.ExitCode != 0 {
		logs, _ := job.Logs(ctx)
		out, _ := io.ReadAll(logs)
		t.Fatalf("the bucket job exits with %d:\n%s", state.ExitCode, out)
	}
	endpoint, err := server.PortEndpoint(ctx, "9000/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	m, err := objects.NewMinio(config.Storage{Endpoint: endpoint, Bucket: bucket, AccessKey: "minioadmin", SecretKey: "minioadmin"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func send(t *testing.T, method, url, contentType string, body []byte) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func openStore(t *testing.T) (*store.Postgres, *pgxpool.Pool) {
	t.Helper()
	pool, err := postgres.Open(context.Background(), sdkconfig.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return store.NewPostgres(pool), pool
}

func erasedRecord(t *testing.T, eventID, userID string) []byte {
	t.Helper()
	payload, err := proto.Marshal(&identityv1.UserErased{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: "platform.identity.v1.UserErased", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func rows(t *testing.T, pool *pgxpool.Pool, from string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type banner struct {
	shop             shop.Shop
	uploadURL, shown string
}

type world struct {
	store  *store.Postgres
	pool   *pgxpool.Pool
	handle consume.Handler
	worker *events.ImageWorker
}

func newWorld(t *testing.T, objs objects.Store) world {
	t.Helper()
	s, pool := openStore(t)
	return world{store: s, pool: pool, handle: events.NewErasureConsumer(s).Handle,
		worker: events.NewImageWorker(s, objs, slog.New(slog.DiscardHandler))}
}

func shopWithBanner(t *testing.T, w world, m *objects.Minio) banner {
	t.Helper()
	h := rpc.NewHandler(w.store, m, nil, slog.New(slog.DiscardHandler))
	ctx := auth.WithPrincipal(t.Context(), auth.Principal{ID: "seller-1", Type: auth.TypeUser, Scopes: []string{"shop.read", "shop.write"}})
	created, err := h.CreateShop(ctx, &shopv1.CreateShopRequest{Name: "An Nhiên", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004"})
	if err != nil {
		t.Fatal(err)
	}
	id := created.GetShop().GetShopId()
	link, err := h.GetShopImageUploadUrl(ctx, &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: "image/png", SizeBytes: int64(len(png))})
	if err != nil {
		t.Fatal(err)
	}
	if code := send(t, http.MethodPut, link.GetUploadUrl(), "image/png", []byte(png)); code != http.StatusOK {
		t.Fatalf("signed PUT = %d", code)
	}
	key := link.GetImageKey()
	updated, err := h.UpdateShop(ctx, &shopv1.UpdateShopRequest{ShopId: id, ExpectedVersion: 1, BannerKey: &key})
	if err != nil {
		t.Fatal(err)
	}
	v, err := w.store.GetByID(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return banner{shop: v, uploadURL: link.GetUploadUrl(), shown: updated.GetShop().GetBannerUrl()}
}

func TestAnErasureRemovesTheShopAndItsImages(t *testing.T) {
	m := startStorage(t)
	w := newWorld(t, m)
	b := shopWithBanner(t, w, m)
	if code := send(t, http.MethodGet, b.shown, "", nil); code != http.StatusOK {
		t.Fatalf("banner without a token = %d, want 200", code)
	}
	listing := b.shown[:strings.Index(b.shown, "/"+bucket)] + "/" + bucket + "?list-type=2"
	if code := send(t, http.MethodGet, listing, "", nil); code != http.StatusForbidden {
		t.Errorf("anonymous listing = %d, want 403", code)
	}
	if err := w.handle(t.Context(), consume.Record{Value: erasedRecord(t, "evt-1", "seller-1")}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.GetByID(t.Context(), b.shop.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the shop is still there: %v", err)
	}
	if err := w.worker.RunOnce(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if code := send(t, http.MethodGet, b.shown, "", nil); code != http.StatusNotFound {
		t.Errorf("banner after the erasure = %d, want 404", code)
	}
	h := rpc.NewHandler(w.store, m, nil, slog.New(slog.DiscardHandler))
	ctx := auth.WithPrincipal(t.Context(), auth.Principal{ID: "seller-1", Type: auth.TypeUser, Scopes: []string{"shop.write"}})
	_, err := h.CreateShop(ctx, &shopv1.CreateShopRequest{Name: "Lại", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004"})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("create after the erasure = %v", err)
	}
}

func TestALateUploadIsDeletedToo(t *testing.T) {
	m := startStorage(t)
	w := newWorld(t, m)
	b := shopWithBanner(t, w, m)
	if err := w.handle(t.Context(), consume.Record{Value: erasedRecord(t, "evt-1", "seller-1")}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := w.worker.RunOnce(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	if code := send(t, http.MethodPut, b.uploadURL, "image/png", []byte(png)); code != http.StatusOK {
		t.Fatalf("late PUT = %d", code)
	}
	if err := w.worker.RunOnce(t.Context(), start.Add(shop.UploadLinkTTL)); err != nil {
		t.Fatal(err)
	}
	if code := send(t, http.MethodGet, b.shown, "", nil); code != http.StatusOK {
		t.Errorf("the second pass ran without a margin: %d", code)
	}
	if err := w.worker.RunOnce(t.Context(), start.Add(shop.UploadLinkTTL+events.SecondPassMargin+time.Minute)); err != nil {
		t.Fatal(err)
	}
	if code := send(t, http.MethodGet, b.shown, "", nil); code != http.StatusNotFound {
		t.Errorf("late upload = %d, want 404", code)
	}
	if n := rows(t, w.pool, "image_deletions"); n != 0 {
		t.Errorf("open deletions = %d, want 0", n)
	}
}

type flaky struct {
	objects.Store
	failures int
	deleted  []string
}

func (f *flaky) DeletePrefix(_ context.Context, prefix string) error {
	if f.failures > 0 {
		f.failures--
		return errors.New("storage is down")
	}
	f.deleted = append(f.deleted, prefix)
	return nil
}

func TestAnImageDeletionIsRepeated(t *testing.T) {
	objs := &flaky{failures: 3}
	w := newWorld(t, objs)
	id := uuid.NewString()
	if _, _, err := w.store.Create(t.Context(), shop.Shop{ID: id, OwnerID: "seller-1", Name: "A", Slug: shop.DefaultSlug(id),
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", Theme: shop.ThemeDefault}); err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"evt-1", "evt-1"} {
		if err := w.handle(t.Context(), consume.Record{Value: erasedRecord(t, event, "seller-1")}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now()
	for pass := 1; pass <= 3; pass++ {
		if err := w.worker.RunOnce(t.Context(), at); err == nil {
			t.Errorf("pass %d reports no failure", pass)
		}
		if n := rows(t, w.pool, "image_deletions"); n != 1 {
			t.Fatalf("after pass %d open deletions = %d", pass, n)
		}
		if err := w.worker.RunOnce(t.Context(), at); err != nil {
			t.Errorf("a pass before the backoff ran: %v", err)
		}
		at = at.Add(time.Hour)
	}
	if err := w.worker.RunOnce(t.Context(), at); err != nil {
		t.Fatal(err)
	}
	if len(objs.deleted) != 1 || objs.deleted[0] != id+"/" || rows(t, w.pool, "image_deletions") != 0 {
		t.Errorf("deleted = %v, open = %d", objs.deleted, rows(t, w.pool, "image_deletions"))
	}
	if err := w.worker.RunOnce(t.Context(), time.Now().Add(15*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if h, p := rows(t, w.pool, "erased_owners"), rows(t, w.pool, "processed_events"); h != 0 || p != 0 {
		t.Errorf("after 14 days: hashes %d, events %d", h, p)
	}
}

func TestHashesAreKeptFor14Days(t *testing.T) {
	// scenario: Shop erasure: Hashes are kept for 14 days
	w := newWorld(t, &flaky{})
	if err := w.handle(t.Context(), consume.Record{Value: erasedRecord(t, "evt-1", "seller-1")}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ days, want int }{{13, 1}, {15, 0}} {
		if err := w.worker.RunOnce(t.Context(), time.Now().Add(time.Duration(c.days)*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if h, p := rows(t, w.pool, "erased_owners"), rows(t, w.pool, "processed_events"); h != c.want || p != c.want {
			t.Errorf("after %d days: hashes %d, events %d, want %d", c.days, h, p, c.want)
		}
	}
}

func TestAFailedImageDeletionLogsNoShopID(t *testing.T) {
	// scenario: Shop erasure: Logs hold no id of the shop
	w := newWorld(t, &flaky{})
	id := uuid.NewString()
	if _, _, err := w.store.Create(t.Context(), shop.Shop{ID: id, OwnerID: "seller-1", Name: "A", Slug: shop.DefaultSlug(id),
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", Theme: shop.ThemeDefault}); err != nil {
		t.Fatal(err)
	}
	if err := w.handle(t.Context(), consume.Record{Value: erasedRecord(t, "evt-1", "seller-1")}); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	worker := events.NewImageWorker(w.store, &flaky{failures: 1}, slog.New(slog.NewTextHandler(&logged, nil)))
	if err := worker.RunOnce(t.Context(), time.Now()); err == nil {
		t.Fatal("a failed deletion is reported")
	}
	if line := logged.String(); strings.Contains(line, id) || !strings.Contains(line, logx.PrincipalFP(id)) {
		t.Errorf("log = %s", line)
	}
}

func TestARecordThatCannotBeReadIsNotRetried(t *testing.T) {
	handle := events.NewErasureConsumer(nil).Handle
	for name, value := range map[string][]byte{"garbage": []byte("\xff\xff"), "no user": erasedRecord(t, "evt-1", ""), "no event id": erasedRecord(t, "", "u")} {
		err := handle(t.Context(), consume.Record{Value: value})
		if err == nil || !strings.HasPrefix(err.Error(), "erasure: ") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
