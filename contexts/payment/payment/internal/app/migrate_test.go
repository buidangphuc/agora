package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func checkNotMigrated(t *testing.T, url string) {
	t.Helper()
	if n := countRows(t, url, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"); n != 0 {
		t.Errorf("%d tables exist after boot; the service must not migrate", n)
	}
	if n := countRows(t, url, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations has %d rows after boot; the service must not migrate", n)
	}
}

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: Booting the service never migrates
	url := testkit.EmptyDB(t).Owner
	s := paySettings(testkit.FreePort(t), url, deadBroker)
	r := start(t, s)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := waitLiveness(ctx, r); err != nil {
		select {
		case <-r.done:
			t.Fatalf("app exited before serving: %v", r.err)
		default:
		}
		t.Fatalf("server not reachable: %v", err)
	}
	checkNotMigrated(t, url)
	callCtx, callCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer callCancel()
	_, err := paymentv1.NewPaymentServiceClient(r.conn).GetPayment(asUser(callCtx, "buyer-1"),
		&paymentv1.GetPaymentRequest{Id: "00000000-0000-0000-0000-000000000001"}, grpc.WaitForReady(true))
	if st, ok := status.FromError(err); !ok || st.Code() != codes.Internal {
		t.Fatalf("GetPayment on unmigrated db = %v, want Internal", err)
	}
	checkNotMigrated(t, url)
}

func TestBootBinaryDoesNotMigrate(t *testing.T) {
	// scenario: Booting the service never migrates
	bin := buildServer(t)
	url := testkit.EmptyDB(t).Owner
	bootBinary(t, bin, "DATABASE_URL="+url)
	checkNotMigrated(t, url)
}
