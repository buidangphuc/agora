package index

import "context"

type PendingTags struct {
	ID          string
	Title       string
	Description string
	CategoryID  string
	SKUs        []SkuDoc
	SeqNo       int
	PrimaryTerm int
}

type Tags struct {
	FacetTags []string
	TagLabels []string
	SKUs      []SkuDoc
	SKULabels []string
}

func (o *OpenSearchIndex) PendingTags(ctx context.Context, after string, limit int) ([]PendingTags, error) {
	hits, err := pendingPage[ListingDoc](ctx, o, "tags_pending", []string{"title", "description", "category_id", "skus"}, after, limit)
	if err != nil {
		return nil, err
	}
	pending := make([]PendingTags, 0, len(hits))
	for _, h := range hits {
		pending = append(pending, PendingTags{
			ID: h.ID, Title: h.Source.Title, Description: h.Source.Description,
			CategoryID: h.Source.CategoryID, SKUs: h.Source.SKUs,
			SeqNo: h.SeqNo, PrimaryTerm: h.PrimaryTerm,
		})
	}
	return pending, nil
}

func (o *OpenSearchIndex) SetTags(ctx context.Context, p PendingTags, t Tags) (bool, error) {
	fields := map[string]any{
		"facet_tags":   orEmpty(t.FacetTags),
		"tag_labels":   orEmpty(t.TagLabels),
		"sku_labels":   orEmpty(t.SKULabels),
		"tags_pending": false,
	}
	if len(t.SKUs) > 0 {
		fields["skus"] = t.SKUs
	}
	return o.setIfUnchanged(ctx, p.ID, p.SeqNo, p.PrimaryTerm, fields)
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
