## Why

The words of orders, returns, payments, refunds, payouts, wallet entries and cash flags stood in many small tables of the apps and of the shared package. The same value could read two ways, an unknown value read "Chưa xác định" on some screens and "Không xác định" on others, and none of it could be read in English.

## What Changes

- The one label table holds these sets in Vietnamese and English; screens read them with `labelOf`.
- Views of orders, returns and payments carry codes and no texts.
- An unknown value reads "Không xác định" everywhere.
- The payment option of a card has the words of the order page, and the staff tab of decided returns reads "Đã chấp nhận hoàn tiền".
- The template shows "Pending" for a pending order.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `typed-app-values`: order and money values read from the one table; unknown values of them are not guessed.
- `undo-contract`: the word of a number that is not a return status.
- `ui-orders`: the badge of an unknown status.

## Impact

`packages/web/contract`, `packages/web/template`, `apps/buyer`, `apps/seller`, `apps/admin`. Web only.

## Non-goals

- Shipment, notice and parcel words.
- The reasons that a buyer picks from and the texts of cancel reasons.
- A language switch.

## Non-functional requirements

- Without a language every text is Vietnamese.
- No stored value, event or call changes, so a rollback by one version is safe.

## Data classification

none: only texts of the apps move.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Words a person acts on | Tampering: a value that the build does not know reads as a known state | The table answers with the unknown text, and tests cover an unknown number |

## Rollout and rollback

Released with the apps. There is no production; a fault is fixed forward.
