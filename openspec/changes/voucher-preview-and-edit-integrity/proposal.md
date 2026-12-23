## Why

`PreviewCheckout` prices vouchers as a service principal, and a service call under a `preview:` id takes a real hold. Every
quote therefore writes a permanent row with the buyer id, uses a quota unit for a moment, and blocks quota or the buyer's
limit for up to 15 minutes when the release fails. No job deletes old rows from `voucher_reservations`.

`UpdateVoucher` writes the end date and quota in one statement and the per-user rules in another, so a failure between
them leaves half of an audited change applied.

## What Changes

- A `preview:` id is validate-only for service callers too. This reverses the earlier rule on purpose: no caller needs a
  real hold under a preview id.
- A daily job deletes released holds and expired unbound holds older than 30 days. Committed and order-bound holds stay.
- `UpdateVoucher` is one conditional UPDATE over all four fields.
- No proto change, migration or new configuration. team-order is unchanged; its release of a preview id is a no-op.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `voucher-reservation-integrity`: previews never hold, and old rows are purged.
- `promotion-admin-vouchers`: an update is all or nothing.

## Impact

`team-promotion`: `internal/rpc`, `internal/store`, `internal/voucher`, `internal/app`. Rollback is a code revert; purged
rows are not restored.

## Non-goals

Removing the release calls from team-order's preview; erasing reservations when a user is erased.

## Non-functional requirements

- A preview writes nothing and takes no advisory lock.
- The purge deletes at most 1000 rows per statement and skips locked rows, so it does not block checkout.

## Data classification

`voucher_reservations.buyer_id`: pseudonymous personal data, purpose redemption limits. Released and expired rows are now
kept 30 days; previews store none.

## Threat model

Authorization is unchanged: a service still needs `promotion.reserve`, and a user stays inside its own namespace. A service
preview can no longer exhaust a voucher's quota.
