## Why

team-order commits flash-sale holds in team-promotion before any order exists, but no row names them. A crash after
the commit, or one failed release, leaves `stock_sold` raised for the rest of the campaign, and buyers see the sale
end early. The cancel path has the same single attempt, and there the saga is already COMPLETED, so no sweep looks at
it. Separately, `voucher_code` is specified as the platform voucher slot, but `CreateOrder` redeemed it on the first
shop's subtotal, booked it as that shop's discount, accepted shop codes, and lost track of the hold when promotion's
reply was lost.

## What Changes

- Checkout stores the attempt's flash hold ids on `order_sagas.flash_holds` before the first commit, removes each id
  after its release succeeded, and keeps the saga PENDING until none is left. The reservation sweep releases them.
- The claim to Cancelled marks the order (`orders.flash_release_owed`); the mark is cleared once every release
  succeeded, and the reservation sweep repeats the rest.
- `voucher_code` goes through the platform voucher slot. Vouchers are held after the flash holds of every group.
- Migrations 0029 (saga column), 0030 (order column) and 0031 (partial index, concurrent). No backfill.
- No proto change, no new RPC, no new configuration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-advertised-price`: flash holds survive a crash or a failed release and are returned by the sweep.
- `order-multishop-checkout`: `CreateOrder` treats `voucher_code` as the platform voucher, and a lost reply leaves no hold.

## Impact

- `team-order`: `internal/order` (checkout, saga, flash pricing, redemption), `internal/store` and its fake, migrations,
  README, FEATURES.yaml.
- API clients that sent a shop code in `voucher_code` are now refused, as the contract already says. The buyer web app
  does not send the field; the e2e helpers send platform vouchers.
- `platform-e2e`: no step asserted the old behaviour.

## Non-goals

Releasing flash holds of orders cancelled before migration 0030; changing how long a voucher or flash hold lives.

## Non-functional requirements

- Release is at least once. team-promotion releases a hold once per id, so a repeat changes nothing.
- The sweep leaves a cancel alone until one release timeout after its claim.
- A keyed checkout whose flash release is still owed keeps its key until the sweep settles it, like an owed voucher.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| flash hold ids (order, listing and variant ids) | `order_sagas.flash_holds` | pseudonymous business record | return campaign stock | with the saga row |
| release mark | `orders.flash_release_owed` | operational state | retry the release | with the order row |

No personal data is added, logged or sent.

## Threat model

- Asset: campaign stock and voucher quota.
- Abuse: releasing the units of a live order to oversell. The sweep reads only PENDING sagas and orders whose own claim
  to Cancelled set the mark, and a placed saga is COMPLETED in the placement transaction.
- Abuse: using a shop code on another shop's goods. The platform slot refuses every code whose scope is not PLATFORM.
- Authorization is unchanged.
