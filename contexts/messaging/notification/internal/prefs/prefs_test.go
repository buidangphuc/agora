package prefs_test

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/alerts"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/prefs"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type fakeRepo struct {
	mu   sync.Mutex
	rows map[string]*notificationv1.NotificationPrefs
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: map[string]*notificationv1.NotificationPrefs{}}
}

func (r *fakeRepo) Get(_ context.Context, userID string) (*notificationv1.NotificationPrefs, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.rows[userID]
	if !ok {
		return nil, store.ErrPrefsNotFound
	}
	return p, nil
}

func (r *fakeRepo) Upsert(_ context.Context, userID string, p *notificationv1.NotificationPrefs) (*notificationv1.NotificationPrefs, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[userID] = p
	return p, nil
}

func newService() (*prefs.Service, *fakeRepo) {
	repo := newFakeRepo()
	return prefs.NewService(repo), repo
}

func TestGetReturnsDefaultsWhenUnset_PreferencesDefaultAndRoundTripPerUser(t *testing.T) {
	svc, _ := newService()

	got, err := svc.Get(context.Background(), "user_a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.GetTypeEnabled()) != 6 {
		t.Fatalf("expected 6 default types, got %d", len(got.GetTypeEnabled()))
	}
	for k, v := range got.GetTypeEnabled() {
		if !v {
			t.Fatalf("expected %s enabled by default", k)
		}
	}
	if !got.GetTypeEnabled()[notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT.String()] {
		t.Fatalf("expected CHAT enabled by default")
	}
	if _, ok := got.GetTypeEnabled()[notificationv1.NotificationType_NOTIFICATION_TYPE_UNSPECIFIED.String()]; ok {
		t.Fatalf("UNSPECIFIED must not be a default type")
	}
}

func TestDefaultPrefsAreFreshCopies_PreferencesDefaultAndRoundTripPerUser(t *testing.T) {
	a := prefs.DefaultPrefs()
	a.TypeEnabled[notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER.String()] = false
	b := prefs.DefaultPrefs()
	if !b.GetTypeEnabled()[notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER.String()] {
		t.Fatalf("mutating one default leaked into the next")
	}
}

func TestUpdateRoundtripAndIsolation_PreferencesDefaultAndRoundTripPerUser(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()

	want := &notificationv1.NotificationPrefs{
		TypeEnabled: map[string]bool{
			notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT.String():  false,
			notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER.String(): true,
		},
	}
	if _, err := svc.Update(ctx, "user_a", want); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := svc.Get(ctx, "user_a")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.GetTypeEnabled()[notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT.String()] {
		t.Fatalf("expected CHAT disabled after update")
	}

	other, err := svc.Get(ctx, "user_b")
	if err != nil {
		t.Fatalf("get user_b: %v", err)
	}
	if !other.GetTypeEnabled()[notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT.String()] {
		t.Fatalf("cross-user leak: user_b CHAT disabled")
	}
}

func TestPrefsInputValidation_AMissingPrefsPayloadIsRejected(t *testing.T) {
	svc, repo := newService()
	ctx := context.Background()

	if _, err := svc.Get(ctx, ""); !errors.Is(err, alerts.ErrEmptyUser) {
		t.Fatalf("expected ErrEmptyUser on empty Get, got %v", err)
	}
	if _, err := svc.Update(ctx, "", &notificationv1.NotificationPrefs{}); !errors.Is(err, alerts.ErrEmptyUser) {
		t.Fatalf("expected ErrEmptyUser on empty Update, got %v", err)
	}
	if _, err := svc.Update(ctx, "user_a", nil); !errors.Is(err, prefs.ErrNilPrefs) {
		t.Fatalf("expected ErrNilPrefs on nil payload, got %v", err)
	}
	if len(repo.rows) != 0 {
		t.Fatalf("rejected updates must store nothing, got %d rows", len(repo.rows))
	}
	got, err := svc.Get(ctx, "user_a")
	if err != nil {
		t.Fatalf("get after rejection: %v", err)
	}
	if len(got.GetTypeEnabled()) != 6 {
		t.Fatalf("expected defaults after rejected update, got %+v", got)
	}
}

func TestSentinelErrorsAreDistinct_AMissingPrefsPayloadIsRejected(t *testing.T) {
	if prefs.ErrNilPrefs == nil || alerts.ErrEmptyUser == nil {
		t.Fatalf("sentinels must be non-nil")
	}
	if errors.Is(prefs.ErrNilPrefs, alerts.ErrEmptyUser) || errors.Is(alerts.ErrEmptyUser, prefs.ErrNilPrefs) {
		t.Fatalf("sentinels must be distinct")
	}
}

func TestContractReservesTheRemovedDigestField(t *testing.T) {
	d := (&notificationv1.NotificationPrefs{}).ProtoReflect().Descriptor()
	if d.Fields().ByNumber(2) != nil || d.Fields().ByName("digest_freq") != nil {
		t.Fatal("NotificationPrefs still has digest_freq")
	}
	if !d.ReservedRanges().Has(2) || !d.ReservedNames().Has("digest_freq") {
		t.Fatal("number 2 and the name digest_freq must stay reserved")
	}
	if d.ParentFile().Enums().ByName("DigestFrequency") != nil {
		t.Fatal("DigestFrequency is still in the contract")
	}
}

func TestPackageHasNoGRPCImport_AMissingPrefsPayloadIsRejected(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "google.golang.org/grpc") {
				t.Fatalf("%s imports %s; domain packages must not depend on grpc", e.Name(), imp.Path.Value)
			}
		}
	}
	if checked == 0 {
		t.Fatalf("package prefs has no non-test source files")
	}
}
