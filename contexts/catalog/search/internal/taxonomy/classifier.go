// Package taxonomy is the search service's client for ai's tag classifier over
// gRPC (AIService.ClassifyTags). The
// indexer calls it while projecting a listing event so the read-model carries
// canonical SPU tags and per-variant (SKU) attributes (add-tag-classifier-filter-
// enrichment). Colour and size are not classified: they are variant options. ai owns the taxonomy; the search service only stores what it returns
// and holds no taxonomy of its own (AGENTS.md rule 3: a call, never a shared DB).
package taxonomy

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
	aiv1 "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"
)

// Variant is the listing variant fields the classifier reads.
type Variant struct {
	ID      string
	Name    string
	SkuCode string
	Price   int64
	Stock   int32
}

// Listing is what is classified: the SPU text plus its variants (may be empty).
type Listing struct {
	Title       string
	Description string
	CategoryID  string
	Variants    []Variant
}

// Classification is ready to be stored on the document.
type Classification struct {
	FacetTags   []string
	TagLabels   []string
	VariantTags map[string][]string
	SKULabels   []string
}

// Classifier classifies one listing. An error means "could not classify" (the
// indexer then marks the document tags_pending); it is never a "no tags" answer.
type Classifier interface {
	Classify(ctx context.Context, l Listing) (Classification, error)
}

// GRPCClassifier calls ai's AIService.ClassifyTags over a connection built
// with upstream.NewClient (service principal ai.classify and the call deadline are
// the connection's options).
type GRPCClassifier struct {
	client aiv1.AIServiceClient
}

// NewGRPCClassifier wraps a connection to ai.
func NewGRPCClassifier(conn grpc.ClientConnInterface) *GRPCClassifier {
	return &GRPCClassifier{client: aiv1.NewAIServiceClient(conn)}
}

// Classify calls ClassifyTags.
func (c *GRPCClassifier) Classify(ctx context.Context, l Listing) (Classification, error) {
	title := strings.TrimSpace(l.Title)
	if len([]rune(title)) < 2 {
		return Classification{}, nil // ai requires a 2+ character title; nothing to classify.
	}
	req := &aiv1.ClassifyTagsRequest{Title: title, Description: l.Description, CategoryId: l.CategoryID}
	for _, v := range l.Variants {
		name := strings.TrimSpace(v.Name)
		if name == "" {
			name = v.SkuCode
		}
		req.Variants = append(req.Variants, &aiv1.ClassifyVariant{
			VariantId: v.ID, Name: name, SkuCode: v.SkuCode, Price: max(v.Price, 0), Stock: max(v.Stock, 0),
		})
	}
	res, err := c.client.ClassifyTags(ctx, req)
	if err != nil {
		return Classification{}, fmt.Errorf("ai ClassifyTags: %w", err)
	}
	return build(l, res), nil
}

// build maps the response to document fields, dropping malformed entries and
// every tag of a group that sellers choose from the list of variant options.
func build(l Listing, r *aiv1.ClassifyTagsResponse) Classification {
	out := Classification{FacetTags: attrKeys(r.GetTags()), TagLabels: labels(r.GetTags())}
	if len(l.Variants) == 0 || len(r.GetSkus()) != len(l.Variants) {
		return out
	}
	out.VariantTags = make(map[string][]string, len(l.Variants))
	var skuTags []*aiv1.ClassifiedTag
	for i, v := range l.Variants {
		tags := r.GetSkus()[i].GetTags()
		out.VariantTags[v.ID] = attrKeys(tags)
		skuTags = append(skuTags, tags...)
	}
	out.SKULabels = labels(skuTags)
	return out
}

func open(t *aiv1.ClassifiedTag) bool {
	return index.ValidAttr(t.GetFacetGroup(), t.GetSlug()) && !variantoptions.List().HasGroup(t.GetFacetGroup())
}

func attrKeys(tags []*aiv1.ClassifiedTag) []string {
	out := []string{}
	for _, t := range tags {
		if open(t) {
			out = append(out, index.AttrKey(t.GetFacetGroup(), t.GetSlug()))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func labels(tags []*aiv1.ClassifiedTag) []string {
	var out []string
	for _, t := range tags {
		name := strings.TrimSpace(t.GetName())
		if name != "" && open(t) {
			out = append(out, index.AttrLabel(t.GetFacetGroup(), t.GetSlug(), name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// MockClassifier is a deterministic test double.
type MockClassifier struct {
	Result Classification
	Err    error
	Calls  []Listing
}

// Classify records the call and returns the canned answer.
func (m *MockClassifier) Classify(_ context.Context, l Listing) (Classification, error) {
	m.Calls = append(m.Calls, l)
	return m.Result, m.Err
}
