## Why

`ListingBaseInfoChanged`, `ListingPricingChanged` and `ListingStatusChanged` are in the contract and `search` and `engagement` handle them,
but no service sends them. `ListingChanged` carries the same facts. The handlers, the partial write of the index and their tests are
code that never runs.

## What Changes

- **BREAKING**: the three messages leave `platform.listing.v1`. Nothing is in production and no stored event has these types.
- `search` handles `ListingChanged` and `ListingStockChanged` of `listing.events`. `PartialUpdate` leaves the index port.
- `engagement` handles `ListingChanged` only.
- An event of any other type is acknowledged and changes nothing, as before.

## Capabilities

### Modified Capabilities
- `search-read-model-deletes`
- `search-retrieval`
- `engagement-sdk-runtime`

## Impact

`contracts`, `search`, `engagement`, the e2e envelope helper. No migration and no new setting.

## Non-functional requirements

- Less work per event: an unknown type is acknowledged without a call to the index or the database.

## Data classification

Public: listing data. No personal data is added.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Search index and follow feed | Tampering: a forged event of a removed type deletes a listing | the type is unknown now and changes nothing |
