package langfuse

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var errNotImplemented = errors.New("langfuse: not implemented")

type Trace struct {
	ID           string
	Timestamp    time.Time
	UserID       string
	Tags         []string
	RequestID    string
	GuardVerdict string
	Question     string
	Answer       string
	Cards        json.RawMessage
	Context      string
	LatencyMS    *float64
	TokenCost    *float64
}

type Score struct {
	ID        string
	TraceID   string
	Name      string
	Value     string
	Comment   string
	Timestamp time.Time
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

type Client struct{}

func New(Config) *Client { return &Client{} }

func (*Client) ListTraces(context.Context, TracesQuery) (TracePage, error) {
	return TracePage{}, errNotImplemented
}

func (*Client) ListScores(context.Context, ScoresQuery) (ScorePage, error) {
	return ScorePage{}, errNotImplemented
}

func (*Client) CreateScore(context.Context, Score) error { return errNotImplemented }

func (*Client) DeleteScore(context.Context, string) error { return errNotImplemented }
