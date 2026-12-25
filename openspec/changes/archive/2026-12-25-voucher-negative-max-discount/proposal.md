## Why

`CreateVoucher` accepts a negative `max_discount`. The contract says that 0 means uncapped, and the discount applies a cap
only when it is positive, so a typing error such as -50000 silently creates a percent voucher with no cap.

## What Changes

- `CreateVoucher` refuses a negative `max_discount` with `INVALID_ARGUMENT`, like the other terms.
- No proto change, migration or new configuration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `promotion-admin-vouchers`: `max_discount` joins the refused terms.

## Impact

`promotion`: `internal/voucher`. The admin form already refuses the value. The seller form sends it and now shows its
generic error instead of creating an uncapped voucher. Rollback is a code revert.

## Non-goals

A database CHECK, and a cap on `max_discount`.

## Non-functional requirements

- The check reads only the request, before any store or audit call.

## Data classification

No personal data is read or stored.

## Threat model

Authorization is unchanged and still runs first. A seller or an admin can no longer create an uncapped voucher by accident.
