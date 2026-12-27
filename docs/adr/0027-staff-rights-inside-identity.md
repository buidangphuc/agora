# ADR-0027 — Staff rights: groups with permissions, inside identity

**Status:** Accepted · **Date:** 2026-12-27 · **Amends:** ADR-0003

## Context

One role `admin` opens everything. A team that runs vouchers would also get account locks, identity documents and payouts. The owner of the
marketplace needs to give a group of people a few rights, and to change those rights without a release.

## Decision

1. **Groups with permissions.** A person's rights are the union of the permissions of their groups. No right is given to a person directly and
   there is no "deny".
2. **The catalogue is code** (`contracts/testdata/staff-permissions.json`, `packages/go/pkg/staffperm`). A permission means something only where a
   service checks it. Groups are rows. `staff.manage` belongs to the owner and no group can hold it.
3. **A staff account is a work account.** The role `staff` is never combined with `buyer` or `seller`, and `BecomeSeller` and hand-off refuse it.
4. **Permissions travel in the `scopes` claim.** The owning service decides; the gateway checks first where a call is for staff only.
5. **Inside `identity`, not a new service.** One transaction joins a membership, the revoked sessions and their outbox rows, and the token is
   signed from these rows at each sign-in and refresh. A separate service would add a call to every sign-in, and its outage would lock out all
   staff. The package `staff` has its own tables and its own gRPC service, so it can move out later.
6. **Taking a right away ends the sessions** in the same transaction. Tokens of staff and of the owner live at most 15 minutes. Any status but
   `active` drops every staff permission.
7. **Every grant is audited first** and fails closed.

Lock order in `identity`: the group rows by id, then the user rows by id.

## Alternatives

- Fixed roles per area in code: each new mix of rights is a release.
- A policy engine (OPA, Cedar, OpenFGA): pays off when rights depend on the single row, and no need does today. It adds an engine and a data feed.

## Consequences

- A screen offers a permission only after its check has merged.
- The token of the owner grows with the catalogue. When it nears the cookie limit, the token carries group ids and the gateway expands them.
- Areas that have not moved still ask for `admin`, so only the owner can use them.
