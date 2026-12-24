## Why

`listing` refuses a storefront with more featured listings than the plan allows with `RESOURCE_EXHAUSTED` and the reason
`PLAN_FEATURED_LIMIT`. The seller app ignores the reason and tells the seller to reload and try again. A FREE seller may
feature no listing at all, so every new try fails and nothing says that the plan is the cause.

## What Changes

- `upsertStorefrontAction` shows `Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại.` for that reason. Every other
  failure of the save keeps the generic text.
- The refusal reasons of `order`, `payment` and `listing` stand in one table, `contracts/testdata/refusal-reasons.json`.
  A Go test compares it with the reasons the services send, and one test per app shows that each has its own text.

## Capabilities

### Modified Capabilities
- `seller-shop-customisation-ui`

## Impact

`apps/seller`. No contract, data, event or configuration change.

## Non-goals

- The picker still allows 6 listings; it does not read the limit of the plan.
- The shop form gets no link to the plans page.

## Non-functional requirements

- No extra request: the reason is already in the answer of `UpsertStorefront`.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The text names only the plan of the signed-in seller. The message of the server is never shown.
- `listing` still enforces the limit; authorization rules are unchanged.
