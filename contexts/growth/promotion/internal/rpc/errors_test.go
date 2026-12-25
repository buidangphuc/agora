package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type failingGetVouchers struct {
	store.VoucherRepository
	err func(ctx context.Context) error
}

func (f failingGetVouchers) GetByCode(ctx context.Context, _ string) (store.Voucher, error) {
	return store.Voucher{}, f.err(ctx)
}

func TestInternalErrorIsGeneric(t *testing.T) {
	cause := errors.New("pq: connection refused to 10.0.0.5")
	r := startRig(t, rigOpts{vouchers: failingGetVouchers{
		err: func(context.Context) error { return cause },
	}})
	_, err := r.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "ANY"})
	st := status.Convert(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("got %v %q, want Internal \"internal error\"", st.Code(), st.Message())
	}
	if strings.Contains(st.Message(), "pq") || strings.Contains(st.Message(), "10.0.0.5") {
		t.Fatalf("message leaks internal detail: %q", st.Message())
	}
}

func TestDuplicateVoucherCodeIsAlreadyExists(t *testing.T) {
	pool := newPostgres(t)
	r := startRig(t, rigOpts{
		vouchers:     store.NewPostgresVoucherRepository(pool),
		reservations: store.NewPostgresReservationRepository(pool),
	})
	req := platformVoucher("DUP-1", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM)
	if _, err := r.vc.CreateVoucher(adminCtx(t), req); err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err := r.vc.CreateVoucher(adminCtx(t), req)
	st := status.Convert(err)
	if st.Code() != codes.AlreadyExists {
		t.Fatalf("second create: got %v %q, want AlreadyExists", st.Code(), st.Message())
	}
	for _, leak := range []string{"DUP-1", "vouchers_code"} {
		if strings.Contains(st.Message(), leak) {
			t.Fatalf("message leaks %q: %q", leak, st.Message())
		}
	}
}

func TestCanceledAndDeadlineMapToCodes(t *testing.T) {
	r := startRig(t, rigOpts{vouchers: failingGetVouchers{
		err: func(ctx context.Context) error { return fmt.Errorf("get voucher: %w", ctx.Err()) },
	}})
	req := &promotionv1.GetVoucherRequest{Code: "ANY"}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.voucherH.GetVoucher(canceled, req); code(err) != codes.Canceled {
		t.Errorf("canceled context: got %v, want Canceled (err=%v)", code(err), err)
	}

	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Hour))
	defer stop()
	if _, err := r.voucherH.GetVoucher(expired, req); code(err) != codes.DeadlineExceeded {
		t.Errorf("expired deadline: got %v, want DeadlineExceeded (err=%v)", code(err), err)
	}
}

func TestGetVoucherNotFoundDoesNotEchoCode(t *testing.T) {
	r := startRig(t, rigOpts{})
	_, err := r.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "NOPE-9"})
	st := status.Convert(err)
	if st.Code() != codes.NotFound || st.Message() != "voucher not found" {
		t.Fatalf("got %v %q, want NotFound \"voucher not found\"", st.Code(), st.Message())
	}
}

func TestDomainPackagesDoNotImportGRPCCodes(t *testing.T) {
	for _, pkg := range []string{"voucher", "flashsale", "subscription", "sponsored", "listing"} {
		out, err := exec.CommandContext(t.Context(), "go", "list", "-f", `{{join .Imports "\n"}}`, "../"+pkg).Output()
		if err != nil {
			t.Fatalf("go list %s: %v", pkg, err)
		}
		for _, imp := range strings.Fields(string(out)) {
			if imp == "google.golang.org/grpc/codes" {
				t.Errorf("internal/%s imports %s in non-test code", pkg, imp)
			}
		}
	}
}

func TestRefusedCallerStoresNoVoucher(t *testing.T) {
	pool := newPostgres(t)
	r := startRig(t, rigOpts{
		vouchers:     store.NewPostgresVoucherRepository(pool),
		reservations: store.NewPostgresReservationRepository(pool),
	})
	_, err := r.vc.CreateVoucher(sellerCtx(t), platformVoucher("OB-NO", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM))
	if code(err) != codes.PermissionDenied {
		t.Fatalf("seller platform voucher: got %v, want PermissionDenied", code(err))
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM vouchers`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("vouchers = %d err=%v, want 0", n, err)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func (b *lockedBuffer) requestIDs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []string
	for line := range bytes.SplitSeq(b.buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if json.Unmarshal(line, &rec) != nil {
			continue
		}
		if id, ok := rec["request_id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func TestCallWithoutRequestIDGetsOneInTheLog(t *testing.T) {
	logs := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r := startRig(t, rigOpts{logger: logger})

	logs.reset()
	if _, err := r.vc.CreateVoucher(adminCtx(t), platformVoucher("RID-1", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP)); err != nil {
		t.Fatalf("create without request id: %v", err)
	}
	logged := logs.requestIDs()
	if len(logged) == 0 {
		t.Fatal("server logged no request_id for the call")
	}
	for _, id := range logged {
		if id != logged[0] {
			t.Fatalf("one call logged the request ids %q", logged)
		}
	}

	logs.reset()
	withID := metadata.AppendToOutgoingContext(adminCtx(t), "x-request-id", "req-9")
	if _, err := r.vc.CreateVoucher(withID, platformVoucher("RID-2", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP)); err != nil {
		t.Fatalf("create with request id: %v", err)
	}
	if logged := logs.requestIDs(); len(logged) == 0 || logged[0] != "req-9" {
		t.Fatalf("logged request ids = %q, want req-9", logged)
	}
}
