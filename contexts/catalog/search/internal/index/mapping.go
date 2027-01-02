package index

import (
	"context"
	"fmt"
	"strings"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
)

// indexMapping: title as search_as_you_type powers both full-text and prefix
// suggestions; status/currency/category_id are keyword filters; price is numeric;
// embedding is a dense vector compared exactly, without an HNSW graph (ADR-0005).
const indexMapping = `{
  "settings": {
    "index": {
      "knn": true,
      "knn.advanced.approximate_threshold": -1
    },
    "analysis": {
      "analyzer": {
        "default": { "type": "standard" },
        "folded":  { "type": "custom", "tokenizer": "standard", "filter": ["lowercase", "asciifolding"] }
      }
    }
  },
  "mappings": {
    "properties": {
      "id":             { "type": "keyword" },
      "title":          {
        "type": "search_as_you_type",
        "fields": { "folded": { "type": "search_as_you_type", "analyzer": "folded" } }
      },
      "description":    {
        "type": "text",
        "fields": { "folded": { "type": "text", "analyzer": "folded" } }
      },
      "status":         { "type": "keyword" },
      "currency":       { "type": "keyword" },
      "price":          { "type": "long" },
      "category_id":    { "type": "keyword" },
      "seller_id":      { "type": "keyword" },
      "shop_id":        { "type": "keyword" },
      "brand_code":     { "type": "keyword" },
      "origin_country": { "type": "keyword" },
      "rating":         { "type": "float" },
      "version":        { "type": "long" },
      "stock":          { "type": "integer" },
      "stock_version":  { "type": "long" },
      "created_at":     { "type": "date", "format": "epoch_millis" },
      "tombstoned_at":  { "type": "date", "format": "epoch_millis" },
      "sold_count":     { "type": "long" },
      "sales_version":  { "type": "long" },
      "rating_avg":     { "type": "double" },
      "review_count":   { "type": "long" },
      "rating_version": { "type": "long" },
      "pending_at":     { "type": "date", "format": "epoch_millis" },
      "embedding":      {
        "type": "knn_vector",
        "dimension": 384,
        "method": {
          "name": "hnsw",
          "engine": "faiss",
          "space_type": "cosinesimil"
        }
      },
      "vector_pending": { "type": "boolean" },
      "facet_tags":     { "type": "keyword" },
      "tag_labels":     { "type": "keyword" },
      "sku_labels":     { "type": "keyword" },
      "tags_pending":   { "type": "boolean" },
      "skus": {
        "type": "nested",
        "properties": {
          "variant_id":  { "type": "keyword" },
          "sku_code":    { "type": "keyword" },
          "name":        { "type": "text" },
          "price":       { "type": "long" },
          "stock":       { "type": "integer" },
          "stock_version": { "type": "long" },
          "is_in_stock": { "type": "boolean" },
          "attrs":       { "type": "keyword" }
        }
      }
    }
  }
}`

// additiveMapping is the put-mapping body for the fields added after the index
// was first created (D10). It must stay identical to their entries in
// indexMapping: an existing index gains them, and a second put (or a concurrent
// one from the other process at boot) is a no-op. An existing field of another
// type makes the put fail, so a boot never runs on a mapping it cannot use.
const additiveMapping = `{
  "properties": {
    "shop_id":       { "type": "keyword" },
    "brand_code":     { "type": "keyword" },
    "origin_country": { "type": "keyword" },
    "stock":         { "type": "integer" },
    "stock_version": { "type": "long" },
    "created_at":    { "type": "date", "format": "epoch_millis" },
    "tombstoned_at": { "type": "date", "format": "epoch_millis" },
    "sold_count":     { "type": "long" },
    "sales_version":  { "type": "long" },
    "rating_avg":     { "type": "double" },
    "review_count":   { "type": "long" },
    "rating_version": { "type": "long" },
    "pending_at":     { "type": "date", "format": "epoch_millis" },
    "facet_tags":    { "type": "keyword" },
    "tag_labels":    { "type": "keyword" },
    "sku_labels":    { "type": "keyword" },
    "tags_pending":  { "type": "boolean" },
    "skus": {
      "type": "nested",
      "properties": {
        "variant_id":  { "type": "keyword" },
        "sku_code":    { "type": "keyword" },
        "name":        { "type": "text" },
        "price":       { "type": "long" },
        "stock":       { "type": "integer" },
        "stock_version": { "type": "long" },
        "is_in_stock": { "type": "boolean" },
        "attrs":       { "type": "keyword" }
      }
    }
  }
}`

// EnsureIndex creates the listings index with indexMapping if it doesn't exist,
// and otherwise idempotently puts the additive fields onto the existing mapping.
func (o *OpenSearchIndex) EnsureIndex(ctx context.Context) error {
	res, err := opensearchapi.IndicesExistsRequest{
		Index: []string{o.name},
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("check index %q: %w", o.name, err)
	}
	defer res.Body.Close()

	if res.StatusCode == 200 {
		return o.ensureAdditiveMapping(ctx)
	}

	createRes, err := opensearchapi.IndicesCreateRequest{
		Index: o.name,
		Body:  strings.NewReader(indexMapping),
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("create index %q: %w", o.name, err)
	}
	defer createRes.Body.Close()
	if createRes.IsError() {
		// Idempotent: a concurrent creator (the query server and the indexer race
		// on cold boot) may have created the index between our exists-check and
		// create. OpenSearch answers the loser with 400 resource_already_exists_exception
		// — treat that as success rather than crashing the process.
		msg := createRes.String()
		if createRes.StatusCode == 400 && strings.Contains(msg, "resource_already_exists_exception") {
			return o.ensureAdditiveMapping(ctx)
		}
		return fmt.Errorf("create index %q: %s", o.name, msg)
	}
	return nil
}

// ensureAdditiveMapping issues the idempotent PUT _mapping for additiveMapping.
func (o *OpenSearchIndex) ensureAdditiveMapping(ctx context.Context) error {
	res, err := opensearchapi.IndicesPutMappingRequest{
		Index: []string{o.name},
		Body:  strings.NewReader(additiveMapping),
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("put mapping on %q: %w", o.name, err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return fmt.Errorf("put mapping on %q (shop_id, brand_code, origin_country, stock, stock_version, created_at, tombstoned_at, sold_count, sales_version, rating_avg, review_count, rating_version, pending_at, facet_tags, tag_labels, sku_labels, tags_pending, skus): %s", o.name, res.String())
	}
	return nil
}
