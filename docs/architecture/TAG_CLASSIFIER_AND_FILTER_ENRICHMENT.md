# Tag classifier and search filters

How a listing and its variants get canonical tags, and how buyers filter by them. The classifier lives in `ai`
(`contexts/ai/ai/app/modules/business/tag_classifier`); `search` calls it while it indexes a listing.

---

## 1. Problem

A product has two levels:

1. **SPU (the listing):** brand, category and features (*Khung Titanium, Chống nước IPX7, Sạc nhanh 65W GaN, Chống ồn ANC*).
2. **SKU (a variant):** color (*Titan Tự Nhiên, Xanh Navy*), storage (*128GB, 256GB, 512GB, 1TB*), size (*S, M, L, XL*), power
   and other variant dimensions.

If filters work only on the listing, a buyer who picks 512GB can land on a product where only the 128GB variant is in stock.
So each variant is classified on its own, and the index stores the variants as nested documents. A filter on color and storage
must then match one and the same variant, and that variant must be in stock.

Color and size are not classified. The seller picks them from the list in
[`contracts/variant-options/options.json`](../../contracts/variant-options/options.json), and `search` reads them from the options
of the variant. The free text of "Khác" never becomes a filter value.

The classifier is a set of rules, not a trained model. It lowercases the text, removes the Vietnamese accents and looks for the
synonyms of each tag as whole words.

---

## 2. Architecture

```mermaid
flowchart TD
  subgraph Write["1. Write a listing"]
    Seller["Seller app"] --> Listing["listing (:50051)<br/>stores listing and variants"]
    Listing --> Outbox["outbox → Kafka: listing.events"]
  end

  subgraph Index["2. Index"]
    Indexer["search-indexer"]
    Classify["ai (:50060)<br/>AIService.ClassifyTags"]
    OS[("OpenSearch index `listings`<br/>facet_tags, nested skus")]
  end

  subgraph Curate["3. Curate the taxonomy"]
    Admin["Admin key"] --> Explore["POST /api/v1/ai/tags/explore"]
    Admin --> Promote["POST /api/v1/ai/tags/promote"]
    Explore --> Candidates["candidates<br/>status exploring"]
    Promote --> Canonical["canonical tags<br/>status promoted"]
    Candidates --> Promote
  end

  Outbox --> Indexer
  Indexer -->|"title, description, category, variants"| Classify
  Classify -->|"SPU tags, tags per variant"| Indexer
  Indexer --> OS
  Buyer["Buyer app: /search"] -->|"tag.&lt;group&gt;, sku.&lt;group&gt; filters"| OS
  Canonical -.-> Classify
```

- The seller does not see or confirm the tags. No app calls the tag routes, and the gateway does not forward `ClassifyTags`.
- `ClassifyTags` accepts only a service principal with the scope `ai.classify`. The indexer calls it as `service-search` with a
  timeout of 2 s.
- If the call fails, the listing is still indexed, with the variants, colors and sizes of the event. The document gets
  `tags_pending: true` and keeps the tags it already had in the other groups. The indexer classifies it again every
  `TAG_SWEEP_INTERVAL` (1 minute) until the call succeeds.
- The taxonomy starts from 17 seed tags in `seed.py`. Promoted and explored tags are kept in Redis (`TAXONOMY_REDIS_DATABASE`,
  default 5; keys `tagtax:v1:canonical` and `tagtax:v1:candidates`).

---

## 3. Classification of a listing and its variants

```mermaid
sequenceDiagram
  autonumber
  participant L as listing
  participant I as search-indexer
  participant AI as ai
  participant OS as OpenSearch

  L->>I: ListingChanged (listing with variants)
  I->>AI: ClassifyTags(title, description, category_id, variants)
  AI->>AI: match SPU tags, then the tags of each variant
  AI-->>I: tags, skus[] (same order as the variants)
  I->>OS: write the document with facet_tags and skus
  L->>I: ListingStockChanged
  I->>OS: update stock and is_in_stock of the variants
```

- **SPU tags** come from the title and the description. A tag of another category counts with 0.6 of its confidence.
- **Variant tags** come from the name, the options and the SKU code of the variant. Only the groups `capacity`, `ram`, `power`,
  `material` and `edition` count for a variant.
- **Color and size** come from the `Variant.options` of the event: `color:<slug>` and `size:<slug>` for a value of the list. A
  value that is not on the list is left out with a warning. The classifier has no such groups, and `search` drops them if it gets them.
- The HTTP route also returns the union of both for each variant (`all_effective_tags`). The index keeps them apart.
- `ClassifyTags` has no field for the variant options: over gRPC a variant is its name (built by `listing` from the options), SKU
  code, price and stock.

---

## 4. Index mapping

The part of the mapping that holds the tags (`contexts/catalog/search/internal/index/mapping.go`, OpenSearch 2.19):

```json
{
  "mappings": {
    "properties": {
      "facet_tags":   { "type": "keyword" },
      "tags_pending": { "type": "boolean" },
      "skus": {
        "type": "nested",
        "properties": {
          "variant_id":  { "type": "keyword" },
          "sku_code":    { "type": "keyword" },
          "name":        { "type": "text" },
          "price":       { "type": "long" },
          "stock":       { "type": "integer" },
          "is_in_stock": { "type": "boolean" },
          "attrs":       { "type": "keyword" }
        }
      }
    }
  }
}
```

`facet_tags` and `skus.attrs` hold `group:slug` entries, for example `connectivity:bluetooth-5-3` or `capacity:512gb`. One
keyword field serves every group, so a new tag or group needs no mapping change.

`SearchListings` takes the filters in its `filters` map (`internal/index/attributes.go`):

| Filter key | Matches |
|---|---|
| `tag.<group>` | `facet_tags` of the listing |
| `sku.<group>` | one variant that is in stock and has every `sku.*` value of the request |

The value is one slug, or up to 20 slugs separated by commas (OR inside a group, AND across groups). The response carries the
facet counts for both kinds, at most 12 values per group; `sku.color` and `sku.size` return every value and refuse one that is not on the list. The buyer app puts the same keys in the URL of `/search`.

---

## 5. API

| Route or RPC | Scope | Use |
|---|---|---|
| gRPC `AIService.ClassifyTags` | `ai.classify`, service principal | the search indexer |
| `POST /api/v1/ai/tags/classify` | `ai.classify` | classify a title and description |
| `POST /api/v1/ai/tags/classify-sku-hierarchy` | `ai.classify` | classify a listing and its variants |
| `GET /api/v1/ai/tags` | `ai.classify` | list the taxonomy (`category_id`, `facet_group`, `status`) |
| `POST /api/v1/ai/tags/explore` | `admin` | find new candidates in a batch of listings |
| `POST /api/v1/ai/tags/promote` | `admin` | make a tag canonical, with synonyms |

The HTTP routes are on `ai` (:8000 in the container, host port 8001 in compose) and use the API keys of `AUTH_API_KEYS`.

### Classify a listing and its variants

`POST /api/v1/ai/tags/classify-sku-hierarchy`

Request:

```json
{
  "spu_title": "Điện thoại Apple iPhone 15 Pro Max Khung Titanium Chống nước IPX7",
  "spu_description": "Camera tiềm vọng 5x chip A17 Pro mạnh mẽ chuyên gaming",
  "category_id": "cat-electronics",
  "variants": [
    {
      "variant_id": "sku-101",
      "name": "Titan Tự Nhiên / 256GB",
      "sku_code": "IP15PM-NAT-256",
      "price": 29990000,
      "stock": 20,
      "options": { "capacity": "256GB" }
    },
    {
      "variant_id": "sku-102",
      "name": "Xanh Navy / 512GB",
      "sku_code": "IP15PM-BLU-512",
      "price": 34990000,
      "stock": 12,
      "options": { "capacity": "512GB" }
    }
  ]
}
```

Response (`200 OK`). It is shortened: each tag has more fields, the second variant is left out, and so are
`sku_specific_tags`, `inherited_spu_tags`, `nested_opensearch_doc` and `execution_time_ms`.

```json
{
  "spu_title": "Điện thoại Apple iPhone 15 Pro Max Khung Titanium Chống nước IPX7",
  "category_id": "cat-electronics",
  "spu_canonical_tags": [
    { "slug": "chong-nuoc-ipx7", "name": "Chống nước IPX7", "facet_group": "feature" },
    { "slug": "chuyen-gaming", "name": "Chuyên Gaming", "facet_group": "usage" }
  ],
  "sku_results": [
    {
      "variant_id": "sku-101",
      "sku_code": "IP15PM-NAT-256",
      "name": "Titan Tự Nhiên / 256GB",
      "price": 29990000,
      "stock": 20,
      "is_in_stock": true,
      "variant_facets": {
        "capacity": "256gb"
      },
      "all_effective_tags": [
        { "slug": "chong-nuoc-ipx7" },
        { "slug": "chuyen-gaming" },
        { "slug": "256gb" }
      ]
    }
  ],
  "spu_facet_filters": {
    "feature": ["chong-nuoc-ipx7"],
    "usage": ["chuyen-gaming"],
    "capacity": ["256gb", "512gb"]
  },
  "total_skus_processed": 2
}
```

`nested_opensearch_doc` is a document of its own shape (`spu_tags`, `spu_facets`, `variants`). The search index does not use it.

### Explore and promote

`explore` looks for wattage, battery capacity, storage, RAM and five material words in the listings of the request. A value seen
at least `min_frequency` times (default 2) with at least `min_confidence` (default 0.65) becomes a candidate, unless an official tag already has its
name or a synonym of it (`Bộ nhớ 128GB` is the official tag `128gb`). No job calls the
route on a schedule, and it does not read the analytics warehouse.

`promote` is a manual decision: it has no frequency or confidence threshold. It can set the category, the facet group and
synonyms. A slug that is neither a candidate nor an official tag is refused with 422, and a candidate that has the name of an
official tag with 409. If Redis is down the call fails and nothing changes. A listing that is already indexed gets the new tag at its next
`ListingChanged` event.

---

## 6. Tests

```bash
cd contexts/ai/ai && uv run --all-extras pytest -q tests/unit/modules/tag_classifier tests/integration/test_tag_routes.py tests/integration/test_taxonomy_restart.py
cd contexts/catalog/search && go test ./internal/taxonomy ./internal/index ./internal/events
```
