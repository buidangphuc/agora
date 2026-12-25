package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
)

// statusDeleted marks a tombstone document (D5). It is never published, so the
// published-only default hides it, and the handler rejects it as a status filter.
const statusDeleted = "deleted"

// writeScript is the one write guard for every whole-document write (D1, D5).
// It runs as a scripted_upsert, so it sees an absent document as an empty
// _source with ctx.op == 'create', and decides in one atomic request:
//
//   - kind 'upsert' on a live document: the base fields are replaced by
//     params.doc unless the incoming version is positive and not newer than
//     the stored one. Stock has its own guard (D2): params.stock is taken with
//     stock_version = version only when that is newer than the stored
//     stock_version (even if the base fields are stale), otherwise the stored
//     stock and stock_version are carried forward. Every sku in params.doc
//     follows the same rule with its own stock_version. created_at (D7) is
//     set-if-absent-or-earlier from params.created_at (a CREATED event's
//     occurred_at, also when its base fields are stale) and otherwise carried
//     forward; it is never written onto a tombstone. When the document carries
//     tags_pending (the tag classifier failed), the stored facet_tags, the labels
//     and, per variant, the stored attrs of every group outside
//     params.option_groups are carried forward, so an outage never wipes a
//     listing's facets. The option groups (colour, size) always come from params.doc.
//   - kind 'upsert' on a tombstone: noop when the incoming version is 0 (no
//     occurred_at) or not newer than the tombstone's; a newer one replaces it.
//   - kind 'delete': writes {id, status: deleted, version, tombstoned_at} and
//     drops every other field, unless the stored document (live or tombstone)
//     is already at or past the delete's version; an unversioned delete keeps
//     the stored version so it cannot lower the guard.
const writeScript = `
Map s = ctx._source;
boolean absent = ctx.op == 'create' || s.isEmpty();
boolean tomb = !absent && 'deleted'.equals(s.status);
long v = ((Number) params.version).longValue();
boolean hasCur = !absent && s.version != null;
long cur = hasCur ? ((Number) s.version).longValue() : 0L;
if (params.kind == 'delete') {
  boolean stale = tomb ? (hasCur && cur >= v) : (v > 0 && hasCur && cur >= v);
  if (stale) {
    ctx.op = 'noop';
  } else {
    long nv = v > 0 ? v : cur;
    s.clear();
    s.id = params.id;
    s.status = 'deleted';
    s.version = nv;
    s.tombstoned_at = params.now;
  }
} else {
  boolean stale = tomb ? (v <= 0 || (hasCur && cur >= v)) : (v > 0 && hasCur && cur >= v);
  boolean live = !(tomb && stale);
  def oldStock = (absent || tomb) ? null : s.stock;
  def oldSV = (absent || tomb) ? null : s.stock_version;
  def oldCreated = (absent || tomb) ? null : s.created_at;
  def oldFacetTags = (absent || tomb) ? null : s.facet_tags;
  def oldTagLabels = (absent || tomb) ? null : s.tag_labels;
  def oldSkus = (absent || tomb) ? null : s.skus;
  def oldSkuLabels = (absent || tomb) ? null : s.sku_labels;
  def oldSold = absent ? null : s.sold_count;
  def oldSalesV = absent ? null : s.sales_version;
  def oldAvg = absent ? null : s.rating_avg;
  def oldReviews = absent ? null : s.review_count;
  def oldRatingV = absent ? null : s.rating_version;
  boolean takeStock = live && params.stock != null && (oldSV == null || ((Number) oldSV).longValue() < v);
  def created = oldCreated;
  if (live && params.created_at != null && (created == null || ((Number) created).longValue() > ((Number) params.created_at).longValue())) {
    created = params.created_at;
  }
  boolean newCreated = live && created != null && (oldCreated == null || ((Number) created).longValue() != ((Number) oldCreated).longValue());
  if (!stale) {
    s.clear();
    s.putAll(params.doc);
    boolean pending = Boolean.TRUE.equals(params.doc.get('tags_pending'));
    if (pending) {
      if (oldFacetTags != null) { s.facet_tags = oldFacetTags; }
      if (oldTagLabels != null) { s.tag_labels = oldTagLabels; }
      if (oldSkuLabels != null && s.skus != null) { s.sku_labels = oldSkuLabels; }
    }
    if (s.skus != null) {
      for (k in s.skus) {
        k.stock_version = v;
        if (oldSkus == null) { continue; }
        for (o in oldSkus) {
          if (!k.variant_id.equals(o.variant_id)) { continue; }
          if (pending && o.attrs != null) {
            if (k.attrs == null) { k.attrs = []; }
            for (a in o.attrs) {
              if (!params.option_groups.contains(a.substring(0, a.indexOf(':')))) { k.attrs.add(a); }
            }
          }
          if (o.stock_version != null && ((Number) o.stock_version).longValue() > v) {
            k.stock = o.stock;
            k.is_in_stock = o.is_in_stock;
            k.stock_version = o.stock_version;
          }
        }
      }
    }
    if (oldSalesV != null) { s.sold_count = oldSold; s.sales_version = oldSalesV; }
    if (oldRatingV != null) { s.rating_avg = oldAvg; s.review_count = oldReviews; s.rating_version = oldRatingV; }
  }
  if (takeStock) {
    s.stock = params.stock;
    s.stock_version = v;
  } else if (!stale && oldSV != null) {
    s.stock = oldStock;
    s.stock_version = oldSV;
  }
  if (live && created != null) {
    s.created_at = created;
  }
  if (stale && !takeStock && !newCreated) {
    ctx.op = 'noop';
  }
}
`

// Upsert adds or replaces a whole document by id through writeScript, so a
// re-delivered, out-of-order or unversioned event never overwrites newer state
// and never revives a tombstone it does not postdate.
func (o *OpenSearchIndex) Upsert(ctx context.Context, doc ListingDoc) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	// Guarded separately by the script: stock (D2) and created_at (D7).
	delete(fields, "stock")
	delete(fields, "created_at")
	var stock, createdAt any
	if doc.Stock != nil {
		stock = *doc.Stock
	}
	if doc.CreatedAt != nil {
		createdAt = *doc.CreatedAt
	}
	return o.write(ctx, doc.ID, map[string]any{
		"kind":          "upsert",
		"version":       doc.Version,
		"doc":           fields,
		"stock":         stock,
		"created_at":    createdAt,
		"option_groups": optionGroups(),
	})
}

func optionGroups() []string {
	groups := []string{}
	for _, g := range variantoptions.List().Groups {
		groups = append(groups, g.ID)
	}
	return groups
}

// Delete writes the tombstone for id through writeScript (D5): the delete
// event's version is recorded so an older event cannot resurrect the listing,
// and tombstoned_at (the indexer's clock) drives the purge (D6).
func (o *OpenSearchIndex) Delete(ctx context.Context, id string, version int64) error {
	return o.write(ctx, id, map[string]any{
		"kind":    "delete",
		"id":      id,
		"version": version,
		"now":     o.now().UnixMilli(),
	})
}

func (o *OpenSearchIndex) write(ctx context.Context, id string, params map[string]any) error {
	body, err := json.Marshal(map[string]any{
		"scripted_upsert": true,
		"upsert":          map[string]any{},
		"script": map[string]any{
			"lang":   "painless",
			"source": writeScript,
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
		return fmt.Errorf("%s doc %q: %w", params["kind"], id, err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return fmt.Errorf("%s doc %q: %s", params["kind"], id, res.String())
	}
	return nil
}

// PurgeTombstones runs delete_by_query on status=deleted AND tombstoned_at <
// olderThan, plus pending documents (no status) whose pending_at is older than
// olderThan. A document with a status is only matched as a tombstone, so a live
// document is never matched. Version conflicts are skipped.
func (o *OpenSearchIndex) PurgeTombstones(ctx context.Context, olderThan time.Time) (int64, error) {
	body, err := json.Marshal(map[string]any{
		"query": map[string]any{"bool": map[string]any{
			"minimum_should_match": 1,
			"should": []any{
				map[string]any{"bool": map[string]any{"filter": []any{
					statusClause(statusDeleted),
					map[string]any{"range": map[string]any{"tombstoned_at": map[string]any{"lt": olderThan.UnixMilli()}}},
				}}},
				map[string]any{"bool": map[string]any{
					"must_not": []any{map[string]any{"exists": map[string]any{"field": filterStatus}}},
					"filter":   []any{map[string]any{"range": map[string]any{"pending_at": map[string]any{"lt": olderThan.UnixMilli()}}}},
				}},
			},
		}},
	})
	if err != nil {
		return 0, err
	}
	refresh := true
	res, err := opensearchapi.DeleteByQueryRequest{
		Index:     []string{o.name},
		Body:      bytes.NewReader(body),
		Conflicts: "proceed",
		Refresh:   &refresh,
	}.Do(ctx, o.client)
	if err != nil {
		return 0, fmt.Errorf("purge tombstones: %w", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return 0, fmt.Errorf("purge tombstones: %s", res.String())
	}
	var out struct {
		Deleted int64 `json:"deleted"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return 0, fmt.Errorf("purge tombstones: decode response: %w", err)
	}
	return out.Deleted, nil
}

// versionGuardScript applies the partial fields only when the incoming version is
// newer than the stored one (AD2), and never on a tombstone, whatever the version
// (D5). With no `upsert`/`scripted_upsert` clause, an update to a missing
// document returns 404 and is a no-op, so a partial update never creates one.
const versionGuardScript = `if ('deleted'.equals(ctx._source.status)) { ctx.op = 'noop'; } else if (params.version > 0 && ctx._source.version != null && ctx._source.version >= params.version) { ctx.op = 'noop'; } else { for (entry in params.fields.entrySet()) { ctx._source[entry.getKey()] = entry.getValue(); } if (params.version > 0) { ctx._source.version = params.version; } }`

// PartialUpdate updates only specific fields of a document without re-indexing
// full text. The version guard (AD2) is enforced by a scripted update: stale
// versions are dropped and a missing document is NOT recreated.
func (o *OpenSearchIndex) PartialUpdate(ctx context.Context, id string, partialDoc map[string]interface{}) error {
	version, _ := partialDoc["version"].(int64)
	fields := make(map[string]interface{}, len(partialDoc))
	for k, v := range partialDoc {
		if k == "version" {
			continue
		}
		fields[k] = v
	}
	updatePayload := map[string]interface{}{
		"script": map[string]interface{}{
			"lang":   "painless",
			"source": versionGuardScript,
			"params": map[string]interface{}{
				"version": version,
				"fields":  fields,
			},
		},
	}
	body, err := json.Marshal(updatePayload)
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
		return fmt.Errorf("partial update doc %q: %w", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil // absent listing: do not create.
	}
	if res.IsError() {
		return fmt.Errorf("partial update doc %q: %s", id, res.String())
	}
	return nil
}
