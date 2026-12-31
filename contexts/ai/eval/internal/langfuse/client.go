package langfuse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

type Trace struct {
	ID            string
	Timestamp     time.Time
	UserID        string
	Tags          []string
	RequestID     string
	GuardVerdict  string
	Question      string
	Answer        string
	Cards         json.RawMessage
	Context       string
	LatencyMS     *float64
	TokenCost     *float64
	GoldVerdict   string
	GoldCriterion string
}

type Score struct {
	ID        string
	TraceID   string
	Name      string
	Value     string
	Comment   string
	Timestamp time.Time
	Metadata  map[string]string
}

type TracesQuery struct {
	Tag   string
	From  time.Time
	Page  int
	Limit int
}

type TracePage struct {
	Traces     []Trace
	TotalPages int
}

type ScoresQuery struct {
	TraceID string
	Page    int
	Limit   int
}

type ScorePage struct {
	Scores     []Score
	TotalPages int
}

type API interface {
	ListTraces(ctx context.Context, q TracesQuery) (TracePage, error)
	ListScores(ctx context.Context, q ScoresQuery) (ScorePage, error)
	CreateScore(ctx context.Context, s Score) error
	DeleteScore(ctx context.Context, id string) error
}

type Config struct {
	BaseURL   string
	PublicKey string
	SecretKey string
	Timeout   time.Duration
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	u := strings.TrimRight(c.cfg.BaseURL, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.cfg.PublicKey, c.cfg.SecretKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("langfuse %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("langfuse %s %s: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("langfuse %s %s: status %d", method, path, resp.StatusCode)
	}
	return data, nil
}

type meta struct {
	TotalPages int `json:"totalPages"`
}

type wireTrace struct {
	ID        string         `json:"id"`
	Timestamp time.Time      `json:"timestamp"`
	UserID    string         `json:"userId"`
	Tags      []string       `json:"tags"`
	Metadata  map[string]any `json:"metadata"`
	Input     any            `json:"input"`
	Output    any            `json:"output"`
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func asFloat(v any) *float64 {
	var f float64
	switch t := v.(type) {
	case float64:
		f = t
	case string:
		parsed, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return nil
		}
		f = parsed
	default:
		return nil
	}
	return &f
}

func (w wireTrace) toTrace() Trace {
	t := Trace{
		ID: w.ID, Timestamp: w.Timestamp, UserID: w.UserID, Tags: w.Tags,
		Question: asString(w.Input),
	}
	t.RequestID = asString(w.Metadata["request_id"])
	t.GuardVerdict = asString(w.Metadata["guard_verdict"])
	t.Context = asString(w.Metadata["context"])
	t.LatencyMS = asFloat(w.Metadata["latency_ms"])
	t.TokenCost = asFloat(w.Metadata["token_cost"])
	t.GoldVerdict = asString(w.Metadata["gold_verdict"])
	t.GoldCriterion = asString(w.Metadata["gold_criterion"])
	switch o := w.Output.(type) {
	case map[string]any:
		t.Answer = asString(o["answer"])
		if cards, ok := o["cards"]; ok {
			t.Cards, _ = json.Marshal(cards)
		}
	default:
		t.Answer = asString(o)
	}
	return t
}

func (c *Client) ListTraces(ctx context.Context, q TracesQuery) (TracePage, error) {
	v := url.Values{}
	if q.Tag != "" {
		v.Set("tags", q.Tag)
	}
	v.Set("orderBy", "id.asc")
	if !q.From.IsZero() {
		v.Set("fromTimestamp", q.From.UTC().Format(time.RFC3339Nano))
	}
	if q.Page > 0 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	data, err := c.do(ctx, http.MethodGet, "/api/public/traces", v, nil)
	if err != nil {
		return TracePage{}, err
	}
	var env struct {
		Data []wireTrace `json:"data"`
		Meta meta        `json:"meta"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return TracePage{}, fmt.Errorf("langfuse traces: %w", err)
	}
	out := TracePage{TotalPages: env.Meta.TotalPages}
	for _, w := range env.Data {
		out.Traces = append(out.Traces, w.toTrace())
	}
	return out, nil
}

func verdictOf(passed bool) string {
	if passed {
		return string(code.VerdictPass)
	}
	return string(code.VerdictFail)
}

func (c *Client) ListScores(ctx context.Context, q ScoresQuery) (ScorePage, error) {
	v := url.Values{}
	if q.TraceID != "" {
		v.Set("traceId", q.TraceID)
	}
	if q.Page > 0 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	data, err := c.do(ctx, http.MethodGet, "/api/public/v2/scores", v, nil)
	if err != nil {
		return ScorePage{}, err
	}
	var env struct {
		Data []struct {
			ID          string    `json:"id"`
			TraceID     string    `json:"traceId"`
			Name        string    `json:"name"`
			StringValue string    `json:"stringValue"`
			Value       any       `json:"value"`
			Comment     string    `json:"comment"`
			Timestamp   time.Time `json:"timestamp"`
		} `json:"data"`
		Meta meta `json:"meta"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return ScorePage{}, fmt.Errorf("langfuse scores: %w", err)
	}
	out := ScorePage{TotalPages: env.Meta.TotalPages}
	for _, s := range env.Data {
		val := s.StringValue
		if val == "" {
			switch x := s.Value.(type) {
			case bool:
				val = verdictOf(x)
			case float64:
				val = verdictOf(x >= 1)
			}
		}
		out.Scores = append(out.Scores, Score{ID: s.ID, TraceID: s.TraceID, Name: s.Name, Value: val, Comment: s.Comment, Timestamp: s.Timestamp})
	}
	return out, nil
}

func (c *Client) CreateScore(ctx context.Context, s Score) error {
	body := map[string]any{
		"id": s.ID, "traceId": s.TraceID, "name": s.Name,
		"value": s.Value, "dataType": "CATEGORICAL",
	}
	if s.Comment != "" {
		body["comment"] = s.Comment
	}
	if len(s.Metadata) > 0 {
		body["metadata"] = s.Metadata
	}
	_, err := c.do(ctx, http.MethodPost, "/api/public/scores", nil, body)
	return err
}

func (c *Client) DeleteScore(ctx context.Context, id string) error {
	_, err := c.do(ctx, http.MethodDelete, "/api/public/scores/"+url.PathEscape(id), nil, nil)
	return err
}

type TraceGetter interface {
	GetTrace(ctx context.Context, id string) (Trace, error)
}

func (c *Client) GetTrace(ctx context.Context, id string) (Trace, error) {
	data, err := c.do(ctx, http.MethodGet, "/api/public/traces/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return Trace{}, err
	}
	var w wireTrace
	if err := json.Unmarshal(data, &w); err != nil {
		return Trace{}, fmt.Errorf("langfuse trace: %w", err)
	}
	return w.toTrace(), nil
}
