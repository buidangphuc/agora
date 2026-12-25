package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
)

type pendingHit[S any] struct {
	ID          string `json:"_id"`
	SeqNo       int    `json:"_seq_no"`
	PrimaryTerm int    `json:"_primary_term"`
	Source      S      `json:"_source"`
}

func pendingPage[S any](ctx context.Context, o *OpenSearchIndex, flag string, fields []string, after string, limit int) ([]pendingHit[S], error) {
	query := map[string]any{
		"size":                limit,
		"_source":             fields,
		"seq_no_primary_term": true,
		"sort":                []any{map[string]any{"id": "asc"}},
		"query": map[string]any{"bool": map[string]any{
			"filter":   []any{map[string]any{"term": map[string]any{flag: true}}},
			"must_not": []any{statusClause(statusDeleted)},
		}},
	}
	if after != "" {
		query["search_after"] = []any{after}
	}
	body, err := json.Marshal(query)
	if err != nil {
		return nil, err
	}
	res, err := opensearchapi.SearchRequest{
		Index: []string{o.name},
		Body:  bytes.NewReader(body),
	}.Do(ctx, o.client)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", flag, err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return nil, fmt.Errorf("read %s: %s", flag, res.String())
	}
	var out struct {
		Hits struct {
			Hits []pendingHit[S] `json:"hits"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("read %s: decode response: %w", flag, err)
	}
	return out.Hits.Hits, nil
}

func (o *OpenSearchIndex) setIfUnchanged(ctx context.Context, id string, seqNo, primaryTerm int, fields map[string]any) (bool, error) {
	body, err := json.Marshal(map[string]any{"doc": fields})
	if err != nil {
		return false, err
	}
	res, err := opensearchapi.UpdateRequest{
		Index:         o.name,
		DocumentID:    id,
		Body:          bytes.NewReader(body),
		IfSeqNo:       &seqNo,
		IfPrimaryTerm: &primaryTerm,
		Refresh:       "true",
	}.Do(ctx, o.client)
	if err != nil {
		return false, fmt.Errorf("heal %q: %w", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusConflict || res.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if res.IsError() {
		return false, fmt.Errorf("heal %q: status %d", id, res.StatusCode)
	}
	return true, nil
}
