## Why

Working on disputes needs the scope `admin`, so a customer care team cannot exist without every other right, and nobody can see the disputes of one person. Steps P7a and P7b of `plans/core-entities/staff.md`.

## What Changes

- Two staff permissions in the new area `support`: `dispute.view` and `dispute.decide`. `dispute.decide` needs `dispute.view` and is sensitive, because a ruling can end in a refund.
- `engagement` and the gateway ask for them instead of `admin`. A party reads its own disputes as before; a member with `dispute.view` reads any dispute without `engagement:read`.
- `ListDisputesRequest` gains `user_id`: only the disputes where this user is the claimant or the defendant. Empty means everybody. An unspecified status keeps meaning every status, with and without `user_id`.
- Admin app: the disputes get their own page `/admin/disputes`, and a customer page shows the account, the orders and the disputes of one person, each part only with its own permission.

## Capabilities

### New Capabilities
- `customer-care-staff-access`: who of the staff reads and decides disputes
- `customer-care-admin-ui`: the dispute page and the customer page of the admin app

### Modified Capabilities
- `dispute-and-qa-access`, `dispute-escalation`, `dispute-audit`, `dispute-cases-ui`, `edge-route-policy`, `engagement-sdk-runtime`, `trust-contract`, `moderation-staff-access`: the requirements that named `admin` for the dispute calls

## Impact

Contract: one additive field, `ListDisputesRequest.user_id = 3`, new comments, and two names in the permission catalogue.
Release: after `moderation-rights`, which is archived before this change. `identity`, then `community edge admin`; the owner signs in again after `identity`.

## Non-goals

- Referral rewards and the end of `/admin/cases`: step P8.
- Support requests and chat reading: they come with `cases`.
- A dispute queue per category, assignment of a dispute to a person.

## Non-functional requirements

- The filter by user is served by the indexes on `claimant_id` and `defendant_id`; a test reads the plan of the query on a real Postgres.
- Paging keeps the cursor and the page limits of `ListDisputes`.
- Every decision is audited first and fails closed, as today.

## Data classification

Personal: claimant and defendant ids, reason, evidence links and resolution of a dispute, shown to the two parties and to `dispute.view`. The `user_id` of a request is personal and is not logged. No new data is stored.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Disputes of other people | Information disclosure: another team or a service reads reasons and evidence | `dispute.view` for a principal of type user; everybody else gets the answer of a stranger |
| Disputes of one person | Information disclosure: a party lists the disputes of another user with `user_id` | `ListDisputes` needs `dispute.view` at the edge and in the service |
| A ruling | Elevation and repudiation: a ruling that moves money without a right or a trace | `dispute.decide`, sensitive, audit entry first, fail closed |
| Rights | Elevation: a permission name in the token of a service | Staff permissions count only for a principal of type user |
