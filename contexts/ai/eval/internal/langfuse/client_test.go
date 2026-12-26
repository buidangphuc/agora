package langfuse_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

func newClient(url string, timeout time.Duration) *langfuse.Client {
	return langfuse.New(langfuse.Config{BaseURL: url, PublicKey: "pk-test", SecretKey: "sk-test", Timeout: timeout})
}

func TestListTracesPagesAndMapsFields_ES01(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[
		 {"id":"t1","timestamp":"2026-12-01T10:00:00.000Z","userId":"hm1","tags":["assistant","feature:price","arm:b"],
		  "metadata":{"request_id":"r1","guard_verdict":"fail","latency_ms":412.5,"token_cost":0.002,"context":"ctx"},
		  "input":"Giá bao nhiêu?","output":{"answer":"100k","cards":[{"title":"A","price":100,"currency":"VND","image_url":"u"}]}},
		 {"id":"t2","timestamp":"2026-12-01T10:01:00.000Z","tags":["assistant","synthetic"],"metadata":{"request_id":"r2"},"input":"q","output":{"answer":"a"}}
		],"meta":{"page":2,"limit":2,"totalItems":5,"totalPages":3}}`)
	}))
	defer srv.Close()

	page, err := newClient(srv.URL, 5*time.Second).ListTraces(context.Background(),
		langfuse.TracesQuery{Tag: "assistant", From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Page: 2, Limit: 2})
	if err != nil {
		t.Fatalf("ListTraces: %v", err)
	}
	if got.Method != http.MethodGet || got.URL.Path != "/api/public/traces" {
		t.Fatalf("request = %s %s", got.Method, got.URL.Path)
	}
	q := got.URL.Query()
	if q.Get("tags") != "assistant" || q.Get("page") != "2" || q.Get("limit") != "2" || q.Get("fromTimestamp") == "" {
		t.Errorf("query = %v", q)
	}
	if u, p, ok := got.BasicAuth(); !ok || u != "pk-test" || p != "sk-test" {
		t.Errorf("basic auth = %q %q %v", u, p, ok)
	}
	if page.TotalPages != 3 || len(page.Traces) != 2 {
		t.Fatalf("page = %+v", page)
	}
	a := page.Traces[0]
	if a.ID != "t1" || a.UserID != "hm1" || a.RequestID != "r1" || a.GuardVerdict != "fail" ||
		a.Question != "Giá bao nhiêu?" || a.Answer != "100k" || a.Context != "ctx" {
		t.Errorf("trace 1 = %+v", a)
	}
	if len(a.Tags) != 3 || a.Tags[2] != "arm:b" {
		t.Errorf("tags = %v", a.Tags)
	}
	if a.LatencyMS == nil || *a.LatencyMS != 412.5 || a.TokenCost == nil || *a.TokenCost != 0.002 {
		t.Errorf("latency/cost = %v %v", a.LatencyMS, a.TokenCost)
	}
	if !a.Timestamp.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("timestamp = %v", a.Timestamp)
	}
	var cards []map[string]any
	if err := json.Unmarshal(a.Cards, &cards); err != nil || len(cards) != 1 || cards[0]["title"] != "A" {
		t.Errorf("cards = %s %v", a.Cards, err)
	}
	b := page.Traces[1]
	if b.UserID != "" || b.LatencyMS != nil || b.TokenCost != nil || b.GuardVerdict != "" || b.Context != "" {
		t.Errorf("trace 2 optional fields = %+v", b)
	}
}

func TestListTracesTimesOut_ES07(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	_, err := newClient(srv.URL, 100*time.Millisecond).ListTraces(context.Background(), langfuse.TracesQuery{Tag: "assistant", Page: 1, Limit: 10})
	if err == nil {
		t.Fatal("want a timeout error")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("returned after %v, timeout not honoured", time.Since(start))
	}
}

func TestListTracesOrdersByIDSoPagesDoNotOverlap_ES01(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[],"meta":{"page":1,"limit":50,"totalItems":0,"totalPages":0}}`)
	}))
	defer srv.Close()
	if _, err := newClient(srv.URL, 5*time.Second).ListTraces(context.Background(), langfuse.TracesQuery{Tag: "assistant", Page: 1, Limit: 50}); err != nil {
		t.Fatalf("ListTraces: %v", err)
	}
	if ob := got.URL.Query().Get("orderBy"); ob != "id.asc" {
		t.Errorf("orderBy = %q, want id.asc so traces sharing a timestamp are not skipped between pages", ob)
	}
}

func TestListTracesServerErrorIsAnError_ES07(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	if _, err := newClient(srv.URL, 5*time.Second).ListTraces(context.Background(), langfuse.TracesQuery{Tag: "assistant", Page: 1, Limit: 10}); err == nil {
		t.Fatal("want an error for HTTP 500")
	}
}

func TestListScoresReadsCategoricalValue_ES05(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = io.WriteString(w, `{"data":[
		 {"id":"s1","traceId":"t1","name":"relevance","dataType":"CATEGORICAL","stringValue":"fail","value":1,"comment":"off topic","timestamp":"2026-12-01T10:05:00.000Z"}
		],"meta":{"page":1,"limit":50,"totalItems":1,"totalPages":1}}`)
	}))
	defer srv.Close()

	page, err := newClient(srv.URL, 5*time.Second).ListScores(context.Background(), langfuse.ScoresQuery{TraceID: "t1", Page: 1, Limit: 50})
	if err != nil {
		t.Fatalf("ListScores: %v", err)
	}
	if got.URL.Path != "/api/public/v2/scores" || got.URL.Query().Get("traceId") != "t1" || got.URL.Query().Get("page") != "1" {
		t.Errorf("request = %s ?%s", got.URL.Path, got.URL.RawQuery)
	}
	if len(page.Scores) != 1 || page.TotalPages != 1 {
		t.Fatalf("page = %+v", page)
	}
	s := page.Scores[0]
	if s.ID != "s1" || s.TraceID != "t1" || s.Name != "relevance" || s.Value != "fail" || s.Comment != "off topic" {
		t.Errorf("score = %+v", s)
	}
}

func TestCreateScoreWritesCategorical_ES05(t *testing.T) {
	var method, path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"h1"}`)
	}))
	defer srv.Close()

	err := newClient(srv.URL, 5*time.Second).CreateScore(context.Background(),
		langfuse.Score{ID: "h1", TraceID: "t1", Name: "human_relevance", Value: "pass", Comment: "ok"})
	if err != nil {
		t.Fatalf("CreateScore: %v", err)
	}
	if method != http.MethodPost || path != "/api/public/scores" {
		t.Fatalf("request = %s %s", method, path)
	}
	want := map[string]any{"id": "h1", "traceId": "t1", "name": "human_relevance", "value": "pass", "dataType": "CATEGORICAL", "comment": "ok"}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("body[%s] = %v, want %v (body %v)", k, body[k], v, body)
		}
	}
}

func TestCreateScoreSendsTheLabellerPseudonym(t *testing.T) {
	var body struct{ Metadata map[string]string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"id":"h1"}`)
	}))
	defer srv.Close()

	err := newClient(srv.URL, 5*time.Second).CreateScore(t.Context(),
		langfuse.Score{ID: "h1", TraceID: "t1", Name: "human_relevance", Value: "fail", Metadata: map[string]string{"labeller": "0123456789abcdef"}})
	if err != nil {
		t.Fatalf("CreateScore: %v", err)
	}
	if len(body.Metadata) != 1 || body.Metadata["labeller"] != "0123456789abcdef" {
		t.Errorf("metadata = %v, want only the labeller pseudonym", body.Metadata)
	}
}

func TestCreateScoreRejectedIsAnError_ES07(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad", http.StatusBadRequest)
	}))
	defer srv.Close()
	if err := newClient(srv.URL, 5*time.Second).CreateScore(context.Background(), langfuse.Score{ID: "h1", TraceID: "t1", Name: "human_relevance", Value: "pass"}); err == nil {
		t.Fatal("want an error for HTTP 400")
	}
}

func TestDeleteScoreCallsDeleteByID_ES05(t *testing.T) {
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := newClient(srv.URL, 5*time.Second).DeleteScore(context.Background(), "h1"); err != nil {
		t.Fatalf("DeleteScore: %v", err)
	}
	if method != http.MethodDelete || path != "/api/public/scores/h1" {
		t.Errorf("request = %s %s", method, path)
	}
}

func TestDeleteScoreServerErrorIsAnError_ES07(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	if err := newClient(srv.URL, 5*time.Second).DeleteScore(context.Background(), "h1"); err == nil {
		t.Fatal("want an error for HTTP 500")
	}
}

func traceWithMetadata(t *testing.T, metadata string) langfuse.Trace {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"t1","timestamp":"2026-12-01T10:00:00.000Z","metadata":`+metadata+`}`)
	}))
	defer srv.Close()
	tr, err := newClient(srv.URL, 5*time.Second).GetTrace(context.Background(), "t1")
	if err != nil {
		t.Fatalf("GetTrace: %v", err)
	}
	return tr
}

func TestFiguresOfTheAssistantTraceAreRead(t *testing.T) {
	sample, err := os.ReadFile("testdata/assistant_trace_metadata.json")
	if err != nil {
		t.Fatal(err)
	}
	tr := traceWithMetadata(t, string(sample))
	if tr.LatencyMS == nil || *tr.LatencyMS != 1235 {
		t.Errorf("latency = %v, want 1235", tr.LatencyMS)
	}
	if tr.TokenCost == nil || *tr.TokenCost != 0.123457 {
		t.Errorf("token cost = %v, want 0.123457", tr.TokenCost)
	}
	if tr.RequestID != "0123456789abcdef0123456789abcdef" || tr.GuardVerdict != "none" {
		t.Errorf("trace = %+v", tr)
	}
}

func TestAFigureThatIsNoNumberIsUnset(t *testing.T) {
	for _, v := range []string{`"NaN"`, `"Inf"`, `"-Infinity"`, `"1e999"`, `""`, `"fast"`, `true`, `null`, `[1]`} {
		tr := traceWithMetadata(t, `{"latency_ms":`+v+`,"token_cost":`+v+`}`)
		if tr.LatencyMS != nil || tr.TokenCost != nil {
			t.Errorf("value %s: latency = %v, cost = %v, want both unset", v, tr.LatencyMS, tr.TokenCost)
		}
	}
}

func answering(t *testing.T, status int, body string) *langfuse.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return newClient(srv.URL, 5*time.Second)
}

func TestAScoreWithoutStringValueIsReadFromItsValue(t *testing.T) {
	for score, want := range map[string]string{
		`{"value":true}`:                        "pass",
		`{"value":false}`:                       "fail",
		`{"value":1}`:                           "pass",
		`{"value":0.99}`:                        "fail",
		`{"value":0}`:                           "fail",
		`{"value":null}`:                        "",
		`{}`:                                    "",
		`{"stringValue":"fail","value":true}`:   "fail",
		`{"stringValue":"","value":true}`:       "pass",
		`{"stringValue":null,"value":0.999999}`: "fail",
	} {
		page, err := answering(t, http.StatusOK, `{"data":[`+score+`],"meta":{"totalPages":1}}`).
			ListScores(t.Context(), langfuse.ScoresQuery{TraceID: "t1", Page: 1, Limit: 50})
		if err != nil || len(page.Scores) != 1 {
			t.Errorf("%s: page = %+v, err = %v", score, page, err)
			continue
		}
		if got := page.Scores[0].Value; got != want {
			t.Errorf("%s is read as %q, want %q", score, got, want)
		}
	}
}

func TestAnUnreadableAnswerIsAnErrorAndNeverAnEmptyPage(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"a login page":                {http.StatusOK, "<html>login</html>", "invalid character"},
		"truncated JSON":              {http.StatusOK, `{"data":[`, "unexpected end of JSON input"},
		"an empty body":               {http.StatusOK, "", "unexpected end of JSON input"},
		"a redirect without location": {http.StatusFound, "", "status 302"},
	} {
		t.Run(name, func(t *testing.T) {
			c := answering(t, tc.status, tc.body)
			scores, scoresErr := c.ListScores(t.Context(), langfuse.ScoresQuery{TraceID: "t1", Page: 1, Limit: 50})
			traces, tracesErr := c.ListTraces(t.Context(), langfuse.TracesQuery{Tag: "assistant", Page: 1, Limit: 50})
			trace, traceErr := c.GetTrace(t.Context(), "t1")
			for call, err := range map[string]error{"ListScores": scoresErr, "ListTraces": tracesErr, "GetTrace": traceErr} {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%s: err = %v, want %q", call, err, tc.want)
				}
			}
			if len(scores.Scores) != 0 || scores.TotalPages != 0 || len(traces.Traces) != 0 || traces.TotalPages != 0 || trace.ID != "" {
				t.Errorf("results beside the error: %+v, %+v, %+v", scores, traces, trace)
			}
		})
	}
}

func TestEveryShapeOfATraceIsReadAsText(t *testing.T) {
	type texts struct{ question, answer, cards, context, goldVerdict, goldCriterion string }
	for body, want := range map[string]texts{
		`{"output":"plain text"}`:              {answer: "plain text"},
		`{"output":null}`:                      {},
		`{}`:                                   {},
		`{"output":{"answer":"a"}}`:            {answer: "a"},
		`{"output":{"answer":"a","cards":[]}}`: {answer: "a", cards: "[]"},
		`{"output":{"cards":[{"title":"A"}]}}`: {cards: `[{"title":"A"}]`},
		`{"output":["a"]}`:                     {answer: `["a"]`},
		`{"output":{"answer":{"text":"a"}}}`:   {answer: `{"text":"a"}`},
		`{"input":{"role":"user"}}`:            {question: `{"role":"user"}`},
		`{"input":"q","metadata":null}`:        {question: "q"},
		`{"metadata":{"context":["c1","c2"]}}`: {context: `["c1","c2"]`},
		`{"metadata":{"gold_verdict":"fail","gold_criterion":"relevance"}}`: {goldVerdict: "fail", goldCriterion: "relevance"},
	} {
		tr, err := answering(t, http.StatusOK, body).GetTrace(t.Context(), "t1")
		if err != nil {
			t.Errorf("%s: %v", body, err)
			continue
		}
		if got := (texts{tr.Question, tr.Answer, string(tr.Cards), tr.Context, tr.GoldVerdict, tr.GoldCriterion}); got != want {
			t.Errorf("%s is read as %+v, want %+v", body, got, want)
		}
	}
}
