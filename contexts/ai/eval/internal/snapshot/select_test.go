package snapshot_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

type wireLangfuse struct {
	traces []map[string]any
}

func (w *wireLangfuse) add(id string, tags []string, meta map[string]any) {
	m := map[string]any{"request_id": "req-" + id, "context": "context " + id}
	for k, v := range meta {
		m[k] = v
	}
	w.traces = append(w.traces, map[string]any{
		"id": id, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "userId": "hmac-" + id, "tags": tags,
		"metadata": m, "input": "question " + id, "output": map[string]any{"answer": "answer " + id, "cards": []any{}},
	})
}

func (w *wireLangfuse) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/api/public/traces":
		_ = json.NewEncoder(rw).Encode(map[string]any{"data": w.traces, "meta": map[string]any{"totalPages": 1}})
	case strings.HasPrefix(r.URL.Path, "/api/public/traces/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/public/traces/")
		for _, tr := range w.traces {
			if tr["id"] == id {
				_ = json.NewEncoder(rw).Encode(tr)
				return
			}
		}
		http.NotFound(rw, r)
	case r.URL.Path == "/api/public/v2/scores":
		_ = json.NewEncoder(rw).Encode(map[string]any{"data": []any{}, "meta": map[string]any{"totalPages": 1}})
	default:
		_, _ = rw.Write([]byte(`{}`))
	}
}

func TestTextOnlyForSelected_ES03(t *testing.T) {
	pool := newDB(t)
	lf := &wireLangfuse{}
	scenarios := []string{"one_match", "many_matches", "no_match", "out_of_scope"}
	for i := 0; i < 80; i++ {
		lf.add(fmt.Sprintf("syn-%02d", i), []string{"assistant", "synthetic", "feature:price", "scenario:" + scenarios[i%4]}, nil)
	}
	gold := map[string]bool{}
	for i := 0; i < 4; i++ {
		id := fmt.Sprintf("gold-%d", i)
		gold[id] = true
		lf.add(id, []string{"assistant", "synthetic", "feature:general", "scenario:one_match"},
			map[string]any{"gold_verdict": "fail", "gold_criterion": "relevance"})
	}
	for i := 0; i < 16; i++ {
		lf.add(fmt.Sprintf("real-%02d", i), []string{"assistant", "feature:price"}, nil)
	}
	srv := httptest.NewServer(lf)
	t.Cleanup(srv.Close)
	client := langfuse.New(langfuse.Config{BaseURL: srv.URL, PublicKey: "pk", SecretKey: "sk"})

	if err := newPoller(pool, client, 100).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_trace_snapshots`); n != 100 {
		t.Fatalf("snapshots = %d, want 100", n)
	}

	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: client})
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"eval.admin"}})
	resp, err := admin.CreateBatch(ctx, &evalv1.CreateBatchRequest{
		Size: 20, Criterion: "relevance", Audience: evalv1.Audience_AUDIENCE_SYNTHETIC, Features: []string{"price"}, GoldRatio: 0.2,
	})
	if err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}

	rows, err := pool.Query(context.Background(), `SELECT trace_id, kind, question, answer, context, COALESCE(expected_verdict, '') FROM eval_items WHERE batch_id = $1::uuid`, resp.GetBatchId())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	withText := map[string]bool{}
	drawn, golds := 0, 0
	for rows.Next() {
		var trace, kind, q, a, c, expected string
		if err := rows.Scan(&trace, &kind, &q, &a, &c, &expected); err != nil {
			t.Fatal(err)
		}
		if q != "question "+trace || a != "answer "+trace || c != "context "+trace {
			t.Errorf("item %s (%s) text = %q %q %q, want the trace's text", trace, kind, q, a, c)
		}
		withText[trace] = true
		switch {
		case gold[trace]:
			golds++
			if kind != "gold" || expected != "fail" {
				t.Errorf("gold item %s kind=%q expected=%q, want gold/fail", trace, kind, expected)
			}
		case strings.HasPrefix(trace, "syn-") && kind == "ordinary":
			drawn++
		default:
			t.Errorf("unselected trace %s (%s) has text in eval_items", trace, kind)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if drawn != 20 || golds != 4 || len(withText) != 24 {
		t.Fatalf("eval_items text for drawn=%d gold=%d traces=%d, want 20, 4 and 24", drawn, golds, len(withText))
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id <> $1::uuid`, resp.GetBatchId()); n != 0 {
		t.Errorf("eval_items rows outside the batch = %d, want 0", n)
	}
}
