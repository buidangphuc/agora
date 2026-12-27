# ADR-0026 — A service may be split by responsibility

**Status:** Accepted by the owner on 2026-12-26 · **Date:** 2026-12-27 · **Amends:** ADR-0020, sections 4 and 6 · **Relates to:** ADR-0002, ADR-0005, ADR-0016

## Context

ADR-0020 adds a package to an existing service by default and splits only for a named reason. A review of the ten databases on 2026-12-26 found areas that change on their own, that
somebody has to answer for, and that have no table, no screen or no owner today: the shop of a seller is one JSON column of `listing`, categories are changed by a migration, tags by a
script. The owner wants people to run such an area without touching the service that happens to hold it, and to release it alone.

## Decision

1. **Responsibility is a reason to split.** Data or an operating area may become a service when all of these hold:
   - a named person or team answers for it, and other people answer for the service that holds it now;
   - it has its own rate of change: rows are edited in daily work, or its rules change without the rest;
   - it has an identifier of its own that other services can store.
2. **The other reasons of ADR-0020 stay**, and so does its default: an area that misses one of the three becomes a package with its own tables, dates of validity and a screen in the service that has it.
3. **Every cut transaction is named.** The ADR or plan of a split lists each transaction that the split cuts and what replaces it: an event with an idempotent consumer, a copy that is
   corrected by version, or a check at the time of use. A split that cuts a transaction over money, stock or access and has no replacement is refused.
4. **An outage is described.** The plan says, per user action, what happens while the new service is down. Browsing, checkout and payment must keep working.
5. **Staff rights are not split.** Groups of staff live in `identity` although another team could answer for them: the token is signed from these rows at every sign-in, and taking a
   right away and revoking the sessions is one transaction. This is the counter-example for points 1 and 3 (ADR-0027).
6. **Stop and measure.** After the first service of this kind (`shop`) the cost is measured in files, days and memory of both environments. If it is too high, the next areas become packages first.

## Services that follow from it

| Service | Context | Takes | Cut transactions are named in |
|---|---|---|---|
| shop | shop (new) | Name, address, look and state of a shop | `plans/core-entities/shop.md` |
| taxonomy | catalog | Categories, tags, option lists | its own plan |
| monetisation | growth | Plans, subscriptions, ads | its own plan |
| cases | community | Disputes, support, reports | its own plan |

Provinces and wards stay a file of the contract (`contracts/admin-units`): one public source, changed by law and not by a team.

## Alternatives considered

- **Keep ADR-0020 as it is.** Rejected by the owner: an area without a person who answers for it stays without a screen and a history.
- **One service for all reference data.** Rejected: it has as many responsible people as areas, so it repeats the problem in one more place.
- **Schemas or packages with a separate release inside one service.** Rejected: a release and a rollback are per context, so a broken shop would take listing and search back with it.

## Consequences

- A small Go service costs 64 to 111 files today. Tests and forms with fixed counts or lists of services read `units.yaml` from now on, so the next three cost less.
- Two more pods per service in each environment.
- Readers hold copies that are some seconds old. Each plan says which decisions may use a copy.
