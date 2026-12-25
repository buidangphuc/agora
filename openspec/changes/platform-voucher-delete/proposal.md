## Why

Stopped and ended platform vouchers stay in the admin list and on the vouchers page for ever, and their codes can never be used again. A plain delete in the database is dangerous: `voucher_reservations` goes with the voucher through `ON DELETE CASCADE`, so the holds of paid orders would vanish.

## What Changes

- `promotion` gains `DeleteVoucher` for `promotion.admin`, audited first as `voucher.delete`.
- A voucher without a reservation is really deleted and its code is free again. A voucher with one is archived: it leaves the lists and the saves, no new reservation is possible, and the stored ones still answer.
- The foreign key of `voucher_reservations` changes from `CASCADE` to `RESTRICT`.
- The admin list and the voucher page get "Xoá voucher" with a confirmation, on stopped and ended vouchers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `promotion-admin-vouchers`: the deletion and its screens.
- `voucher-reservation-integrity`: reservations outlive the deletion of a voucher.
- `edge-route-policy`: one more admin procedure.
- `audit-query-contract`: the action `voucher.delete`.

## Impact

`contracts/platform/{promotion,audit}/v1`, `contracts/testdata/audit-catalogue.json`, `packages/go/pkg/auditx`, `promotion` (migration `0009_voucher_archive`), `edge/gateway`, `apps/admin`.

## Non-goals

- Deleting a shop voucher or a voucher bound to a buyer.
- Bringing an archived voucher back.

## Decisions

- Really delete only what was never used, because orders, refunds and reservations point to the rest.
- Archiving also sets `active` to false, so that a voucher that ended without a stop is refused like a stopped one.
- An archived voucher answers `NOT_FOUND` to `GetVoucher` and to a second `DeleteVoucher`. Its code stays taken.
- A reservation that was released or expired is purged after some days. A voucher that has only such reservations counts as used until then.

## Non-functional requirements

- Correctness: the deletion locks the voucher row before it looks for reservations, and a reservation locks the same row, so neither can miss the other.
- Availability: a deletion needs `audit`; nothing changes when it is down.
- Compatibility: additive contract.

## Data classification

`vouchers.archived_at` is internal. No personal data is added. The audit event holds the id of the admin, the code and whether a reservation pointed to the voucher (`used`), as for the other voucher actions.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Platform vouchers | Elevation of privilege: a seller or an admin without `promotion.admin` deletes one | scope at the edge and in the service, pinned policy set |
| Platform vouchers | Repudiation | audit event first, refused when audit is down |
| Reservations of paid orders | Tampering: a deletion removes them | `RESTRICT`, row lock, archive instead of delete |
| Running voucher | Denial of service: a wrong click ends a campaign | only a stopped or ended voucher, with a confirmation |
