## Why

- `order` decides a refused flash hold by its own copy of a word of `promotion`; a renamed or new word passes unnoticed.
- `ListSponsoredSlotsRequest.ad_placement` is in the contract and nothing reads it.

## What Changes

- `ReserveFlashSaleStockResponse.refusal` is set exactly when `reserved` is false. The text `reason` stays filled until its readers are gone.
- `order` decides by `refusal`.
- `ListSponsoredSlots` reads `ad_placement`; when it is set it wins over the text `placement`.

## Capabilities

### Modified Capabilities
- `flash-stock-contract`
- `order-advertised-price`
- `promotion-ads-serving`

## Impact

`promotion`, `order` and two contract comments. No field is added or removed, no table changes. Deploy `promotion` before `order`.

## Non-goals

- Removing `reason` and `placement`.

## Non-functional requirements

- No new call, query or stored value: the cost of a reserve and of a slot list is unchanged.

## Data classification

No personal data is added, read or stored.

## Threat model

- No new RPC, caller or permission. `ReserveFlashSaleStock` stays service only.
- An unknown `ad_placement` from a public caller is `INVALID_ARGUMENT`, as an unknown `placement` is today.
- A refusal that `order` does not know is handled as a changed price: nothing is held and no order is placed.
