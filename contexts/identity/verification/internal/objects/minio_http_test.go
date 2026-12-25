package objects_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
)

func minioAnswering(t *testing.T, status int) (*objects.Minio, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if status == http.StatusOK {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", "42")
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	m, err := objects.NewMinio(storageCfg(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	return m, srv
}

func TestStatReportsMissingOnlyFor404(t *testing.T) {
	ctx := context.Background()
	m, _ := minioAnswering(t, http.StatusOK)
	if info, err := m.Stat(ctx, "kyc/u-1/a"); err != nil || info != (objects.Info{Size: 42, ContentType: "image/png"}) {
		t.Errorf("status 200: Stat = %+v, %v", info, err)
	}
	m, _ = minioAnswering(t, http.StatusNotFound)
	if _, err := m.Stat(ctx, "kyc/u-1/a"); !errors.Is(err, objects.ErrNotFound) {
		t.Errorf("status 404: err = %v, want ErrNotFound", err)
	}
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
		m, _ := minioAnswering(t, status)
		if _, err := m.Stat(ctx, "kyc/u-1/a"); err == nil || errors.Is(err, objects.ErrNotFound) {
			t.Errorf("status %d: err = %v, want an error other than ErrNotFound", status, err)
		}
	}
}

func TestDeleteSucceedsOnlyForDeletedOrMissing(t *testing.T) {
	for status, deleted := range map[int]bool{
		http.StatusNoContent:           true,
		http.StatusNotFound:            true,
		http.StatusForbidden:           false,
		http.StatusInternalServerError: false,
	} {
		m, _ := minioAnswering(t, status)
		if err := m.Delete(context.Background(), "kyc/u-1/a"); (err == nil) != deleted {
			t.Errorf("status %d: err = %v, want deleted=%v", status, err, deleted)
		}
	}
}

func TestUnreachableStorageIsAnError(t *testing.T) {
	m, srv := minioAnswering(t, http.StatusNoContent)
	srv.Close()
	if _, err := m.Stat(context.Background(), "kyc/u-1/a"); err == nil || errors.Is(err, objects.ErrNotFound) {
		t.Errorf("Stat err = %v, want an error other than ErrNotFound", err)
	}
	if err := m.Delete(context.Background(), "kyc/u-1/a"); err == nil {
		t.Error("Delete of an unreachable storage reported success")
	}
}
