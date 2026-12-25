## Why

A variant had one free-text name. The colour and size facets of the search were guessed from its words by the tag classifier of
`ai`, after the accents were removed:

- "Đỏ", "Hồng", "Xám / XXL" matched nothing, so no filter offered or found them.
- "Xanh đen" became matte black, "Bình nước 2 L" size L, and "Đèn bàn trang trí" black and pearl white.
- The seller got no warning.

Owner decision: the seller chooses colour and size of a variant from a list that depends on the category, with "Khác" as free text
that never enters the filters.

## What Changes

- One data file, `contracts/variant-options/options.json`, lists the groups `color` and `size`, their value slugs, the Vietnamese
  labels and the categories of each value set. Go units and the web apps read this file.
- **BREAKING**: `Variant` gets `options` (group, then a value slug or a custom text). `listing` requires at least one option per
  variant, refuses a value that is not on the list of the category, and derives `Variant.name` from the options. A name sent by a
  client is ignored.
- `listing` stores the options, and its events carry them.
- `search` builds the `color` and `size` attributes of a variant from the options only, also while the classifier is down. A
  `sku.color` or `sku.size` filter with an unknown value is refused.
- `ai` no longer knows the facet groups `color` and `size`: seed tags, synonyms and both enum members are removed. The other groups stay.
- The seller form has one select per group instead of the free name. The product page and the search filters show the labels.
- Seed data and the end-to-end steps send options.

## Capabilities

### New Capabilities
- `variant-options`

### Modified Capabilities
- `tag-taxonomy-enrichment`
- `typed-app-values`

## Impact

`contracts`, `listing` (migration 0003), `search`, `ai`, `apps/seller`, `apps/buyer`, `packages/web/contract`, `tools/seed`, `e2e`.
Carts, orders and emails keep reading `Variant.name`. The search index is rebuilt by a replay of `listing.events`; there is no
production and no real data.

## Non-goals

- No list for other dimensions (capacity, RAM, material). `ai` still classifies those groups from the title, the variant name and the SKU code.
- No screen for editing the list. A change of the list is a change of the file.
- No conversion of stored free names. An old variant has no options until its seller saves the listing again.
- Two variants of one listing may have the same options, as two variants could have the same name.

## Non-functional requirements

- The list is read once at start and kept in memory. The check of a write needs no call and no query.
- No new request on any page: the labels are part of the app.

## Data classification

Public: the options are part of a public listing. A custom text is seller content like the title. It is deleted with the variant.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Search filters | Tampering: a seller adds free text to the filters | only listed slugs become attributes; `listing` and `search` both check the list |
| Variant name in carts and emails | Tampering: long text or control characters | the custom text is trimmed, at most 50 characters, without control characters; the client name is ignored |
| Search query | Injection through a filter value | the slug pattern and the closed list are checked before the query is built |
| Listing of another seller | Elevation of privilege | unchanged: scope and ownership are checked before the options |
