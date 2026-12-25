package index

import "context"

type PendingVector struct {
	ID          string
	Title       string
	Description string
	SeqNo       int
	PrimaryTerm int
}

func (o *OpenSearchIndex) PendingVectors(ctx context.Context, after string, limit int) ([]PendingVector, error) {
	hits, err := pendingPage[ListingDoc](ctx, o, "vector_pending", []string{"title", "description"}, after, limit)
	if err != nil {
		return nil, err
	}
	pending := make([]PendingVector, 0, len(hits))
	for _, h := range hits {
		pending = append(pending, PendingVector{
			ID: h.ID, Title: h.Source.Title, Description: h.Source.Description,
			SeqNo: h.SeqNo, PrimaryTerm: h.PrimaryTerm,
		})
	}
	return pending, nil
}

func (o *OpenSearchIndex) SetVector(ctx context.Context, p PendingVector, vec []float32) (bool, error) {
	return o.setIfUnchanged(ctx, p.ID, p.SeqNo, p.PrimaryTerm, map[string]any{"embedding": vec, "vector_pending": false})
}
