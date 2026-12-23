package edge

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
)

func servedServices(t *testing.T) []string {
	t.Helper()
	e := NewEdge(token.NewVerifier("http://127.0.0.1:1/jwks", time.Minute), nil, time.Second, 0, 100000, 100000)
	mux := NewMux(&upstream.Clients{}, e, nil, CockpitConfig{}, slog.New(slog.DiscardHandler))
	serves := func(method protoreflect.MethodDescriptor) bool {
		path := "/" + string(method.Parent().FullName()) + "/" + string(method.Name())
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte{0xff}))
		req.Header.Set("Content-Type", "application/proto")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w.Code != http.StatusNotFound
	}
	var served []string
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(fd.Path()), "platform/") {
			return true
		}
		for i := range fd.Services().Len() {
			sd := fd.Services().Get(i)
			for j := range sd.Methods().Len() {
				if serves(sd.Methods().Get(j)) {
					served = append(served, string(sd.FullName()))
					break
				}
			}
		}
		return true
	})
	return served
}

func unitPorts(t *testing.T) map[string]int {
	t.Helper()
	raw, err := os.ReadFile("../../../../units.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ports := map[string]int{}
	unit := ""
	name := regexp.MustCompile(`^  ([a-z0-9-]+):$`)
	port := regexp.MustCompile(`^    port: (\d+)$`)
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSuffix(line, "\n")
		if m := name.FindStringSubmatch(line); m != nil {
			unit = m[1]
		} else if m := port.FindStringSubmatch(line); m != nil {
			ports[unit], _ = strconv.Atoi(m[1])
		}
	}
	return ports
}

func TestCockpitRosterCoversEveryServedService(t *testing.T) {
	rows := map[string]string{}
	ports := unitPorts(t)
	for _, row := range cockpitRoster {
		if want, ok := ports[row.name]; !ok || row.port != want {
			t.Errorf("row %s has port %d, units.yaml says %d", row.name, row.port, want)
		}
		for _, svc := range row.rpcServices {
			if other, ok := rows[svc]; ok {
				t.Errorf("%s is counted in two rows, %s and %s", svc, other, row.name)
			}
			rows[svc] = row.name
		}
	}
	served := servedServices(t)
	if len(served) < 27 {
		t.Fatalf("only %d services found: %v", len(served), served)
	}
	for _, svc := range served {
		if rows[svc] == "" {
			t.Errorf("%s has no cockpit row", svc)
		}
		delete(rows, svc)
	}
	for svc, row := range rows {
		t.Errorf("row %s names %s, which the gateway does not serve", row, svc)
	}
}
