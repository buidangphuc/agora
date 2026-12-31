package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
)

// stockScript applies a ListingStockChanged (D2): a noop on a tombstone or when
// nothing in the event is newer than what is stored. The base stock is guarded by
// stock_version and every nested sku by its own stock_version, because an event
// carries only the variants that changed. version (the base-field guard) is left
// alone. It runs without an upsert clause, so a missing document is a 404 and
// nothing is created.
const stockScript = `Map s = ctx._source;
boolean changed = false;
if (!'` + statusDeleted + `'.equals(s.status)) {
  if (s.stock_version == null || ((Number) s.stock_version).longValue() < params.sv) {
    s.stock = params.stock;
    s.stock_version = params.sv;
    changed = true;
  }
  if (params.variants != null && s.skus != null) {
    for (v in params.variants) {
      for (k in s.skus) {
        if (v.id.equals(k.variant_id) && (k.stock_version == null || ((Number) k.stock_version).longValue() < params.sv)) {
          k.stock = v.stock;
          k.is_in_stock = ((Number) v.stock).intValue() > 0;
          k.stock_version = params.sv;
          changed = true;
        }
      }
    }
  }
}
if (!changed) { ctx.op = 'noop'; }`

// VariantStock is one variant's stock from a ListingStockChanged.
type VariantStock struct {
	ID    string `json:"id"`
	Stock int32  `json:"stock"`
}

// VariantStockUpdater is the optional Index capability that also projects variant
// stock onto the nested skus (is_in_stock drives the sku.* filters and facets). It is
// a separate interface so Index fakes need not grow a method; the consumer uses it
// when the index offers it and the event carries variants.
type VariantStockUpdater interface {
	UpdateStockWithVariants(ctx context.Context, id string, stock int32, version int64, variants []VariantStock) error
}

// UpdateStock projects a stock change onto an existing document under the
// stock_version guard. An absent document (404) is acknowledged as a no-op.
func (o *OpenSearchIndex) UpdateStock(ctx context.Context, id string, stock int32, version int64) error {
	return o.UpdateStockWithVariants(ctx, id, stock, version, nil)
}

// UpdateStockWithVariants is UpdateStock plus the per-variant stock of the nested
// skus, each under its own stock_version.
func (o *OpenSearchIndex) UpdateStockWithVariants(ctx context.Context, id string, stock int32, version int64, variants []VariantStock) error {
	params := map[string]any{"stock": stock, "sv": version}
	if len(variants) > 0 {
		params["variants"] = variants
	}
	body, err := json.Marshal(map[string]any{
		"script": map[string]any{
			"lang":   "painless",
			"source": stockScript,
			"params": params,
		},
	})
	if err != nil {
		return err
	}
	res, err := opensearchapi.UpdateRequest{
		Index:      o.name,
		DocumentID: id,
		Body:       bytes.NewReader(body),
		Refresh:    "true",
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("update stock %q: %w", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil // unknown listing: a stock event never creates a document.
	}
	if res.IsError() {
		return fmt.Errorf("update stock %q: %s", id, res.String())
	}
	return nil
}

const salesScript = `Map s = ctx._source;
boolean absent = ctx.op == 'create' || s.isEmpty();
boolean tomb = !absent && '` + statusDeleted + `'.equals(s.status);
boolean skip = false;
if (tomb && s.version != null && ((Number) s.version).longValue() >= params.v) { skip = true; }
if (!absent && s.sales_version != null && ((Number) s.sales_version).longValue() >= params.v) { skip = true; }
if (skip) {
  ctx.op = 'noop';
} else {
  s.sold_count = params.sold;
  s.sales_version = params.v;
  if (absent || tomb || s.status == null) { s.pending_at = params.now; }
}`

const ratingScript = `Map s = ctx._source;
boolean absent = ctx.op == 'create' || s.isEmpty();
boolean tomb = !absent && '` + statusDeleted + `'.equals(s.status);
boolean skip = false;
if (tomb && s.version != null && ((Number) s.version).longValue() >= params.v) { skip = true; }
if (!absent && s.rating_version != null && ((Number) s.rating_version).longValue() >= params.v) { skip = true; }
if (skip) {
  ctx.op = 'noop';
} else {
  s.rating_avg = params.avg;
  s.review_count = params.reviews;
  s.rating_version = params.v;
  if (absent || tomb || s.status == null) { s.pending_at = params.now; }
}`

func (o *OpenSearchIndex) UpdateSales(ctx context.Context, id string, soldCount int64, version int64) error {
	return o.writeProjection(ctx, id, "update sales", salesScript, map[string]any{
		"sold": soldCount,
		"v":    version,
		"now":  o.now().UnixMilli(),
	})
}

func (o *OpenSearchIndex) UpdateRating(ctx context.Context, id string, avg float64, reviewCount int64, version int64) error {
	return o.writeProjection(ctx, id, "update rating", ratingScript, map[string]any{
		"avg":     avg,
		"reviews": reviewCount,
		"v":       version,
		"now":     o.now().UnixMilli(),
	})
}

func (o *OpenSearchIndex) writeProjection(ctx context.Context, id, op, source string, params map[string]any) error {
	body, err := json.Marshal(map[string]any{
		"scripted_upsert": true,
		"upsert":          map[string]any{},
		"script": map[string]any{
			"lang":   "painless",
			"source": source,
			"params": params,
		},
	})
	if err != nil {
		return err
	}
	res, err := opensearchapi.UpdateRequest{
		Index:      o.name,
		DocumentID: id,
		Body:       bytes.NewReader(body),
		Refresh:    "true",
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("%s %q: %w", op, id, err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return fmt.Errorf("%s %q: %s", op, id, res.String())
	}
	return nil
}
