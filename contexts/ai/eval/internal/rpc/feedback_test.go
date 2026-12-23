package rpc_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

const (
	fbKey = "feedback-test-key"
	fbTTL = time.Hour
)

type fakeConsent struct {
	mu      sync.Mutex
	granted map[string]bool
	err     error
	calls   []string
}

func (f *fakeConsent) GetUserConsent(_ context.Context, userID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, userID)
	if f.err != nil {
		return false, f.err
	}
	return f.granted[userID], nil
}

func (f *fakeConsent) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func userHMAC(user string) string {
	m := hmac.New(sha256.New, []byte(fbKey))
	m.Write([]byte(user))
	return hex.EncodeToString(m.Sum(nil))
}

func fbSnapshot(t *testing.T, pool *pgxpool.Pool, traceID, requestID, owner string) {
	t.Helper()
	h := ""
	if owner != "" {
		h = userHMAC(owner)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ($1, $2, $3, '{assistant}', 'price', now())`,
		traceID, requestID, h); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}
}

func fbEnv(t *testing.T, c *fakeConsent) (*rpc.FeedbackService, *pgxpool.Pool) {
	t.Helper()
	pool := newDB(t)
	return rpc.NewFeedbackService(rpc.FeedbackDeps{Pool: pool, Consent: c, UserHMACKey: fbKey, PendingTTL: fbTTL}), pool
}

func asScoped(id string, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: auth.TypeUser, Scopes: scopes})
}

func thumbs(t *testing.T, pool *pgxpool.Pool, trace string) int {
	t.Helper()
	return count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = $1`, trace)
}

func TestConsentingBuyerThumbStored_ER09(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: false})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !resp.GetStored() {
		t.Fatal("stored = false, want true")
	}
	var verdict, mode, labeler string
	if err := pool.QueryRow(context.Background(), `SELECT verdict, mode, labeler_id FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-1'`).Scan(&verdict, &mode, &labeler); err != nil {
		t.Fatalf("read label: %v", err)
	}
	if verdict != "fail" || mode != "covert" || labeler != "buyer-1" {
		t.Errorf("verdict=%q mode=%q labeler=%q, want fail covert buyer-1", verdict, mode, labeler)
	}
}

func TestHelpfulThumbIsPass_ER09(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: true}); err != nil {
		t.Fatalf("err = %v", err)
	}
	var verdict string
	if err := pool.QueryRow(context.Background(), `SELECT verdict FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-1'`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "pass" {
		t.Errorf("verdict = %q, want pass", verdict)
	}
}

func TestWithoutConsentNothingStored_ER10(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: true})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if resp.GetStored() {
		t.Error("stored = true, want false")
	}
	if n := thumbs(t, pool, "t-1"); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
	if c.callCount() != 1 {
		t.Errorf("consent calls = %d, want 1", c.callCount())
	}
}

func TestConsentUnavailableFailsClosed_ER11(t *testing.T) {
	c := &fakeConsent{err: errors.New("identity down")}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	_, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: true})
	if code(err) != codes.Unavailable {
		t.Fatalf("code = %v (%v), want Unavailable", code(err), err)
	}
	if n := thumbs(t, pool, "t-1"); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
}

func pending(t *testing.T, pool *pgxpool.Pool, requestID string) int {
	t.Helper()
	return count(t, pool, `SELECT count(*) FROM eval_pending_feedback WHERE request_id = $1`, requestID)
}

func resolvePending(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	if err := store.New(pool).ResolvePendingFeedback(context.Background(), now); err != nil {
		t.Fatalf("ResolvePendingFeedback: %v", err)
	}
}

func TestForeignRequestIdNotFound_ER12(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true, "buyer-2": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-2", "req-2", "buyer-2")
	_, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-2", Helpful: true})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
	if n := thumbs(t, pool, "t-2"); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
	if n := pending(t, pool, "req-2"); n != 0 {
		t.Errorf("pending votes = %d, want 0", n)
	}
}

func TestEarlyVoteStoredPendingThenAttached_ER34(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	req := &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-late", Helpful: true}
	resp, err := svc.RecordAssistantFeedback(asBuyer(), req)
	if err != nil || !resp.GetStored() {
		t.Fatalf("before snapshot: resp=%v err=%v, want stored", resp, err)
	}
	if n := pending(t, pool, "req-late"); n != 1 {
		t.Fatalf("pending votes = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb'`); n != 0 {
		t.Fatalf("labels before snapshot = %d, want 0", n)
	}
	fbSnapshot(t, pool, "t-late", "req-late", "buyer-1")
	resolvePending(t, pool, time.Now())
	var verdict, mode, labeler string
	if err := pool.QueryRow(context.Background(), `SELECT verdict, mode, labeler_id FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-late'`).Scan(&verdict, &mode, &labeler); err != nil {
		t.Fatalf("read label: %v", err)
	}
	if verdict != "pass" || mode != "covert" || labeler != "buyer-1" {
		t.Errorf("verdict=%q mode=%q labeler=%q, want pass covert buyer-1", verdict, mode, labeler)
	}
	if n := pending(t, pool, "req-late"); n != 0 {
		t.Errorf("pending votes after attach = %d, want 0", n)
	}
}

func TestEarlyVoteChangedBeforeSnapshotKeepsLatest(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	for _, helpful := range []bool{true, false} {
		if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-x", Helpful: helpful}); err != nil {
			t.Fatal(err)
		}
	}
	if n := pending(t, pool, "req-x"); n != 1 {
		t.Fatalf("pending votes = %d, want 1", n)
	}
	fbSnapshot(t, pool, "t-x", "req-x", "buyer-1")
	resolvePending(t, pool, time.Now())
	var verdict string
	if err := pool.QueryRow(context.Background(), `SELECT verdict FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-x'`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "fail" {
		t.Errorf("verdict = %q, want fail", verdict)
	}
}

func TestEarlyVoteWithoutConsentNotKept(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{}}
	svc, pool := fbEnv(t, c)
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-nc", Helpful: true})
	if err != nil || resp.GetStored() {
		t.Fatalf("resp=%v err=%v, want OK with stored false", resp, err)
	}
	if n := pending(t, pool, "req-nc"); n != 0 {
		t.Errorf("pending votes = %d, want 0", n)
	}
	if c.callCount() != 1 {
		t.Errorf("consent calls = %d, want 1", c.callCount())
	}
}

func TestEarlyVoteConsentUnavailableFailsClosed(t *testing.T) {
	c := &fakeConsent{err: errors.New("identity down")}
	svc, pool := fbEnv(t, c)
	_, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-u", Helpful: true})
	if code(err) != codes.Unavailable {
		t.Fatalf("code = %v, want Unavailable", code(err))
	}
	if n := pending(t, pool, "req-u"); n != 0 {
		t.Errorf("pending votes = %d, want 0", n)
	}
}

func TestEarlyVoteWithMismatchedOwnerDropped(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-other", Helpful: false})
	if err != nil || !resp.GetStored() {
		t.Fatalf("resp=%v err=%v, want stored", resp, err)
	}
	fbSnapshot(t, pool, "t-other", "req-other", "buyer-2")
	resolvePending(t, pool, time.Now())
	if n := thumbs(t, pool, "t-other"); n != 0 {
		t.Errorf("labels = %d, want 0 (owner mismatch)", n)
	}
	if n := pending(t, pool, "req-other"); n != 0 {
		t.Errorf("pending votes = %d, want 0 (dropped)", n)
	}
}

func TestExpiredPendingVoteSwept(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-old", Helpful: true}); err != nil {
		t.Fatal(err)
	}
	resolvePending(t, pool, time.Now().Add(fbTTL+time.Minute))
	if n := pending(t, pool, "req-old"); n != 0 {
		t.Fatalf("pending votes after expiry = %d, want 0", n)
	}
	fbSnapshot(t, pool, "t-old", "req-old", "buyer-1")
	resolvePending(t, pool, time.Now().Add(fbTTL+time.Minute))
	if n := thumbs(t, pool, "t-old"); n != 0 {
		t.Errorf("labels = %d, want 0 (expired vote)", n)
	}
}

func TestPendingVoteAttachedWhenSnapshotAlreadyStored(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-race", Helpful: true}); err != nil {
		t.Fatal(err)
	}
	fbSnapshot(t, pool, "t-race", "req-race", "buyer-1")
	resolvePending(t, pool, time.Now())
	resolvePending(t, pool, time.Now())
	if n := thumbs(t, pool, "t-race"); n != 1 {
		t.Errorf("labels = %d, want 1", n)
	}
}

func TestOwnershipBeforeConsent(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-2", "req-2", "buyer-2")
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-2", Helpful: true})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v (resp %v), want NotFound", code(err), resp)
	}
	if c.callCount() != 0 {
		t.Errorf("consent calls = %d, want 0", c.callCount())
	}
}

func TestEmptyUserIDNotFound(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-syn", "req-syn", "")
	ctx := asScoped("", "ai:use")
	_, e1 := svc.RecordAssistantFeedback(ctx, &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-syn", Helpful: true})
	_, e2 := svc.RecordAssistantFeedback(ctx, &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-none", Helpful: true})
	if code(e1) != codes.NotFound || code(e2) != codes.NotFound {
		t.Fatalf("codes = %v, %v, want NotFound", code(e1), code(e2))
	}
	if status.Convert(e1).Message() != status.Convert(e2).Message() {
		t.Errorf("messages differ: %q vs %q", status.Convert(e1).Message(), status.Convert(e2).Message())
	}
	if c.callCount() != 0 {
		t.Errorf("consent calls = %d, want 0", c.callCount())
	}
	if n := thumbs(t, pool, "t-syn"); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
}

func TestRepeatThumbReplaces_ER13(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	for _, helpful := range []bool{true, false} {
		resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: helpful})
		if err != nil || !resp.GetStored() {
			t.Fatalf("helpful=%v: resp=%v err=%v", helpful, resp, err)
		}
	}
	if n := thumbs(t, pool, "t-1"); n != 1 {
		t.Fatalf("labels = %d, want 1", n)
	}
	var verdict string
	if err := pool.QueryRow(context.Background(), `SELECT verdict FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-1'`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "fail" {
		t.Errorf("verdict = %q, want fail", verdict)
	}
}

func TestThumbNeedsAiUse_ER14(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	fbSnapshot(t, pool, "t-1", "req-1", "buyer-1")
	req := &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: true}
	if _, err := svc.RecordAssistantFeedback(context.Background(), req); code(err) != codes.Unauthenticated {
		t.Errorf("no principal: code = %v, want Unauthenticated", code(err))
	}
	if _, err := svc.RecordAssistantFeedback(asScoped("buyer-1", "eval.label"), req); code(err) != codes.PermissionDenied {
		t.Errorf("no scope: code = %v, want PermissionDenied", code(err))
	}
	if n := thumbs(t, pool, "t-1"); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
	if c.callCount() != 0 {
		t.Errorf("consent calls = %d, want 0", c.callCount())
	}
}

func TestRequestIDLengthBounded_ER15(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	long := strings.Repeat("r", 128)
	fbSnapshot(t, pool, "t-long", long, "buyer-1")
	for name, id := range map[string]string{"empty": "", "129": strings.Repeat("r", 129)} {
		if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: id, Helpful: true}); code(err) != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument", name, code(err))
		}
	}
	if c.callCount() != 0 {
		t.Errorf("consent calls = %d, want 0", c.callCount())
	}
	resp, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: long, Helpful: true})
	if err != nil || !resp.GetStored() {
		t.Fatalf("128 chars: resp=%v err=%v, want stored", resp, err)
	}
}

func TestDirectVoteSupersedesOlderPendingVote(t *testing.T) {
	c := &fakeConsent{granted: map[string]bool{"buyer-1": true}}
	svc, pool := fbEnv(t, c)
	if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-flip", Helpful: true}); err != nil {
		t.Fatal(err)
	}
	fbSnapshot(t, pool, "t-flip", "req-flip", "buyer-1")
	if _, err := svc.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-flip", Helpful: false}); err != nil {
		t.Fatal(err)
	}
	if n := pending(t, pool, "req-flip"); n != 0 {
		t.Errorf("pending votes after direct vote = %d, want 0", n)
	}
	resolvePending(t, pool, time.Now())
	var verdict string
	if err := pool.QueryRow(context.Background(), `SELECT verdict FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 't-flip'`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "fail" {
		t.Errorf("verdict = %q, want fail (newer direct vote)", verdict)
	}
}
