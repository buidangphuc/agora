package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
)

type PendingVector struct {
	ID          string
	Title       string
	Description string
	SeqNo       int
	PrimaryTerm int
}

func (o *OpenSearchIndex) PendingVectors(ctx context.Context, after string, limit int) ([]PendingVector, error) {
	query := map[string]any{
		"size":                limit,
		"_source":             []string{"title", "description"},
		"seq_no_primary_term": true,
		"sort":                []any{map[string]any{"id": "asc"}},
		"query": map[string]any{"bool": map[string]any{
			"filter":   []any{map[string]any{"term": map[string]any{"vector_pending": true}}},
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
		return nil, fmt.Errorf("pending vectors: %w", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return nil, fmt.Errorf("pending vectors: %s", res.String())
	}
	var out struct {
		Hits struct {
			Hits []struct {
				ID          string `json:"_id"`
				SeqNo       int    `json:"_seq_no"`
				PrimaryTerm int    `json:"_primary_term"`
				Source      struct {
					Title       string `json:"title"`
					Description string `json:"description"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("pending vectors: decode response: %w", err)
	}
	pending := make([]PendingVector, 0, len(out.Hits.Hits))
	for _, h := range out.Hits.Hits {
		pending = append(pending, PendingVector{
			ID: h.ID, Title: h.Source.Title, Description: h.Source.Description,
			SeqNo: h.SeqNo, PrimaryTerm: h.PrimaryTerm,
		})
	}
	return pending, nil
}

func (o *OpenSearchIndex) SetVector(ctx context.Context, p PendingVector, vec []float32) (bool, error) {
	body, err := json.Marshal(map[string]any{
		"doc": map[string]any{"embedding": vec, "vector_pending": false},
	})
	if err != nil {
		return false, err
	}
	res, err := opensearchapi.UpdateRequest{
		Index:         o.name,
		DocumentID:    p.ID,
		Body:          bytes.NewReader(body),
		IfSeqNo:       &p.SeqNo,
		IfPrimaryTerm: &p.PrimaryTerm,
		Refresh:       "true",
	}.Do(ctx, o.client)
	if err != nil {
		return false, fmt.Errorf("set vector %q: %w", p.ID, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusConflict || res.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if res.IsError() {
		return false, fmt.Errorf("set vector %q: status %d", p.ID, res.StatusCode)
	}
	return true, nil
}
