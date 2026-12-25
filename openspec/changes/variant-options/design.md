## Context

`Variant.name` was free text. `search` sent it to `ai`, which matched synonyms without accents, and stored the result as
`skus.attrs`. The filter and facet code of `search` works on `group:slug` keywords and stays as it is.

## Decisions

### D1. One JSON file in the contract

`contracts/variant-options/options.json`:

```json
{
  "customTextMaxLength": 50,
  "groups": [
    { "id": "color", "label": "Màu sắc", "sets": [
      { "id": "basic", "categories": ["cat-fashion"], "values": [{ "slug": "do", "label": "Đỏ" }] }
    ] },
    { "id": "size", "label": "Kích cỡ", "sets": [
      { "id": "clothing", "label": "Quần áo", "categories": ["cat-fashion"], "values": [{ "slug": "l", "label": "L" }] }
    ] }
  ]
}
```

- A set is a colour family or a size scale. Its `categories` say where its values may be used. A slug is unique in its group.
- Go: the package `contracts/variant-options` embeds and checks the file. The shared Go image gets the folder through its allow-list.
- Web: `packages/web/contract/src/variant-options.ts` imports the file from `contracts`. The boundary check lets the contract
  package import JSON data of `contracts` and nothing else outside itself. The buyer and seller images get the folder through
  their allow-lists.
- Not chosen: an RPC that serves the list. It adds a call to the search page and to the form for data that changes with a release.
- Not chosen: a proto enum for the values. Labels and categories would need a second source.

### D2. The contract

`VariantOption { VariantOptionGroup group; oneof choice { string value; string custom_text; } }`, `Variant.options = 8`. The
group is an enum because it is a closed set that code handles. The `oneof` makes "both" impossible on the wire.

### D3. Rules in `listing`

For every variant of a create or an update, after scope and ownership and before the screen and any write:

1. At least one option, at most one per group, and a known group.
2. A value must be on the list of its group for the category of the listing.
3. A custom text is trimmed, has 1 to 50 characters and no control character.
4. The options are ordered as the groups of the file. The name is the labels and texts joined with " / ", for example "Đỏ / L".

A break is `INVALID_ARGUMENT`. The admin path has the same rules. The name is stored in the existing column, so every reader
of the name keeps working.

### D4. Storage

Migration 0003 adds `listing_variants.options JSONB NOT NULL DEFAULT '[]'` with a check that it is an array. The options are always
read and written with their variant, so a table of their own would only add a query.

### D5. Search

- `skus.attrs` = `color:<slug>` and `size:<slug>` from the options, plus the tags of the other groups from `ai`.
- An option that the list does not know is left out and logged as a warning; the listing is still indexed. A custom text is never an attribute.
- When `ai` fails, the document has the variants of the event with their colour and size. The write script adds the stored
  attributes of the other groups to the variant with the same id. Before, the whole stored variants were kept.
- The facet label of a colour or size is the label of the list. The names of the other groups come from the classifier (`sku_labels`).
- `sku.color` and `sku.size` accept only listed slugs. The limit of 12 values per facet group stays for the open groups. The two
  closed groups return every value.

### D6. `ai`

`FacetGroup.COLOR` and `FacetGroup.SIZE` are removed with their seed tags, so neither a synonym nor a promotion can bring the guess
back. A stored tag of these groups is skipped by the existing handling of unreadable entries.

A variant name still goes to `ai` for capacity, RAM, power, material and edition. "Đen / 256GB" with "256GB" as "Khác" gives
`capacity:256gb`: a tag of the taxonomy, not the text of the seller.

### D7. Web

| Data / State | Owner | Type | Lifecycle |
|---|---|---|---|
| list of options | `@fe-platform/contract/variant-options` | constant | build |
| chosen options per row | `ListingForm` | React state | until saved; a value that the new category does not have is cleared |
| selected variant | `PurchaseContext` | existing | unchanged |
| selected facet values | URL of `/search` | existing | an unknown colour or size is dropped by the parser |

The form shows the hint that "Khác" is not used by the filters. A row without an option is not sent, as a row without a name before.
A row with "Khác" and an empty text is an error at the field.

## Risks

- Colour and size of a stored variant without options are gone from the filters until the seller saves the listing. Accepted: no real data.
- A slug that is removed from the file makes stored variants fail on the next save. The form shows the empty select.
