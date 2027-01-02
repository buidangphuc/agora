## Why

The listing service refuses for many causes with one bare gRPC code, so the seller app guesses the cause: removing a
reserved variant reads as a locked listing. It also stores free values that should be checked (SKU, currency, category,
description length, variant image, bundle title), shows custom variant text without screening it, and has no field for
brand, origin or weight, so sellers write them in prose.

initiative: ui-system (round R1, package BE-CATALOG)

## What Changes

- Every refusal a seller can meet for a state or a limit carries an ErrorInfo reason of domain `listing`, with the limit
  as metadata where the rule has one. A locked listing, a reserved variant and stock below zero have their own reasons.
- Title 1 to 200 characters, description 5,000, bundle title 1 to 120, currency VND, SKU `[A-Za-z0-9._-]{1,64}` unique
  per seller, a category that exists, a variant image that is a key of the upload service.
- Custom variant text and SKU are screened with the title; a bundle title is screened.
- Migration `listing/0007` cleans the rows and adds the CHECKs.
- Optional attributes: brand from a seeded table, a brand text, origin country, weight; search filters and counts by
  brand and indexes origin. Size lists for the six categories without one, colours for food.
- A saved search keeps its filters, at most 200 characters, no duplicate.

## Capabilities

### New Capabilities

- `listing-attributes`: brand, origin and weight of a listing, and the brand list.

### Modified Capabilities

- `listing-write`: refusal reasons, limits and checks.
- `listing-bundle-integrity`: title limit, screening, reasons.
- `variant-options`: screening of custom text, size and colour lists.
- `search-query-correctness`: brand filter, saved search.

## Impact

`contexts/catalog/listing`, `contexts/catalog/search`, `contexts/catalog/migrations`, `contracts` (listing and search
protos, refusal table, variant options), `e2e`.

## Non-goals

- Words for the reasons and any app screen (packages WORDS, SELLER-FORMS, BUYER-FORMS).
- A request path for new brands, material, package size, warranty.

## Non-functional requirements

- The new checks need no extra read on a write: category and SKU are decided by constraints in the write transaction.
- A listing write screens as before; adding a custom text or a SKU to a published listing costs one screen call.
- A bundle creation makes one screen call and fails closed when the screen does not answer.
- Reasons carry numbers and codes, no user text except the SKU of the caller.

## Data classification

public: listing, variant and bundle text. No personal data is added.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Public listing text | Tampering: prohibited words or contacts hidden in a variant text, SKU or bundle title | They pass the same screen as the title |
| Variant image of a buyer page | Spoofing: an address of another site | Only an object key of the upload service is stored |
| SKU of a seller | Information disclosure: a refusal tells whether a SKU is used | Uniqueness is per seller, so the answer tells only about the caller's own rows |
| Listing tables | Denial of service: unbounded text | Limits in the service and in CHECKs |

## Rollout and rollback

`listing` and its migration image together. The migration cuts or empties rows that break a rule; agora has no real
data. The down migration drops the constraints and does not restore cut text.
