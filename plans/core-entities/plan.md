# One plan: the shop, staff rights, then taxonomy, monetisation and cases

Status: both parts approved by the owner on 2026-12-27 and merged into this plan. Base: `origin/main` 80c475297. Round 1 started on 2026-12-27.

**Who writes what (owner, 2026-12-27).** Subagents run Sonnet 5.6 with low effort and write code and tests. The leading session writes the specs, reviews every diff,
writes the parts of token, revoke and money that are easy to get wrong, and runs the gate.

| File | Holds |
|---|---|
| `plan.md` | Goal, decisions, common rules, the order of all steps, what comes after |
| [shop.md](shop.md) | Design of the shop; fixes F1 to F3 and M1 to M3, steps S0 to S5 |
| [staff.md](staff.md) | Design of staff rights and the admin app; steps P1 to P9 |

If a detail file and this file disagree, this file wins.

## 1. Goal

Things that change over time and that somebody answers for get their own id, their own data and their own screen, and the people who run them get
exactly the rights for that screen. The two halves are one goal: a service split by responsibility is of little use while one `admin` role opens all of them.

**Done when**

- a seller opens a shop, every listing and order names it by `shop_id`, and it can be closed while its owner still buys;
- the owner makes a group "Đội voucher" on a screen, its members see only vouchers, and every service refuses them everything else;
- an order team finds and handles orders in the admin app;
- no service, gateway or page checks the scope `admin` for a user any more.

**Failure even if it works:** checkout or the ban of a user needs one more service to be up; staff act without an audit entry; a new area opens to
somebody by accident; staff of a shop or several shops later need a new design.

**Not in scope:** brands, staff of a shop, several shops per owner, a location service, carriers, a policy engine, approval by a second person.

## 2. Decisions of the owner

| Topic | Decision |
|---|---|
| Shop | A service of its own, first. Who manages a shop comes later |
| Brand | Dropped: no field, no filter, no approval |
| ADR-0020 | May be amended |
| Service map | New services: shop, taxonomy, monetisation, cases. Other areas become packages in the service that has them |
| Who gives staff rights | Only the owner of the marketplace |
| Staff accounts | Separate from shopping accounts |
| Second person for money actions | Not now (P9 stays closed) |
| Shipping fee (S5) | 20,000 in the same province, 30,000 in the same region, 35,000 otherwise; 2, 3 and 4 days |
| Return window (M1) | 15 days; the product page is corrected |
| Payout (M2) | Money is held until the return window has ended and no return is open |
| Money of a banned seller (M3) | Frozen; staff release or reject it |

**Plan fees and held money (decided 2026-12-27).** A plan fee may use held money. The money stays inside the marketplace, and a later refund can at worst leave a small debt in the wallet.

## 3. Rules where the two halves meet

These settle what the two separate plans left open or answered differently.

1. **Names.** A right of staff is a permission `<object>.<verb>` from the catalogue. A scope of a service or of a normal user keeps its present form.
   So `shop.read` and `shop.write` are scopes of users and services, `shop.view` and `shop.suspend` are permissions of staff.
2. **New services never check `admin`.** `shop` starts after P1 and asks for `shop.suspend` from its first day; taxonomy, monetisation and cases do the same.
   The owner holds every permission, so nothing is closed to them.
3. **Staff read at least what a visitor reads.** The role `staff` carries the visitor scopes. The first staff plan gave it none, so a member of the order team could
   not have loaded a product name. `shop.read` is added to visitors, buyers, sellers, the owner and `staff` in the same PR (S1), not to `labeler`.
4. **Two kinds of rights on a shop.** The owner of a shop passes `canManage(principal, shop)`; staff pass a permission. Neither is a way around the other.
5. **Audit follows the permission**, not the scope `admin`, for every step after P1. `shop.suspend` writes its audit entry first and fails closed.
6. **A screen comes with its area.** Every admin page is an entry in `areas.ts`. The page for suspending a shop is part of S2b.
7. **The owner holds the whole catalogue**, derived from it in code. A test pins it.
8. **Fixes before the rename use the old scope.** M3 is built before the finance step and asks for `admin`; P6 renames it to `payout.decide`.
9. **ADR numbers.** 0026: when an area may become a service (S0). 0027: staff rights inside `identity` (P1b).
10. **Migrations.** One new file per step and database, taken when the branch merges; the merged `0001` files are never edited.

## 4. Order

A row starts when the row above has merged and is healthy in dev. Tracks in one row build at the same time.

| Round | Shop | Staff rights | Money | Why they can run together |
|---|---|---|---|---|
| 1 | **F** with **M1**, and **S0** | **P1a to P1d** (voucher team) | | F touches `notification` and the renewal and ads of `promotion`; P1c the voucher and campaign handlers; S0 tooling |
| 2 | **S1** (service `shop`) | **P2** (staff management) | **M2**, then **M3** | The small first PR of S1 changes `identity` and `audit` and merges before P2 starts; the rest is new code. M2 edits `order` and `payment` |
| 3 | **S2a** (copy, `shop_id`, screens) | **P3a, P3b** (orders and returns) | | P3 edits the return code of `order`, so M2 is merged; S2a leaves `order` alone |
| 4 | **S2b** (rules, close, suspend) | **P5** (seller verification, users) | | Different services |
| 5 | **S3a** (old storefront goes) | **P6** (finance) | | P6 renames what M3 added |
| 6 | **S3b** (drop the table), then **stop and measure** | **P4** (moderation) | | P4 edits `listing`; it merges after S3b was released alone and is healthy |
| 7 | **S4** (`shop_id` on orders and search) | **P7a, P7b** (customer care) | | `order`, `listing`, `search` against `engagement`; `user.view` exists since P5 |
| 8 | **S5** (shipping fee) | | | |
| 9 | | **P8** (the scope `admin` goes) | | Last, because it touches every service |

**What you can use, and when:** voucher team after round 1, order team after round 3, shops that close and get suspended after round 4.

**Files both tracks edit:** `edge/gateway/internal/edge/policy.go` with its pinned test, `authz/scopes.go`, `staff-permissions.json`, `audit-catalogue.json`,
`areas.ts`. Each edit is an added line. Whoever merges second merges `main` into the branch and runs the gate again.

**Working rules**

- Each step is one OpenSpec change, red test first, green on the local gate, every PR merged by the owner. A step that changes `contracts` starts with a contract PR of its own (`AGENTS.md`, rule 4):
  P1, P2, P3, P7, M2, M3, S1, S2a, S3a, S4 and S5, and any other step whose change turns out to need one.
- One session leads all tracks; there is one plan and one list of open steps.
- Archived first, because the steps change requirements that exist only in these open changes: `typed-value-sets` before F; `platform-voucher-delete` before P1c; `first-shop-name` and
  `erased-seller-create-guard` before S2a; `cod-refund-abuse` before P3; `review-unhide` before P4; `provider-refunds` before P6; `address-administrative-units` before S5; `referral-review` before P8.

**Releases**

One at a time; a release takes everything merged so far, from every track. The order never changes, and each call is healthy before the next:

1. `platform`, when a database, a role or a topic is new.
2. `audit`, when an audit action is new. It refuses names it does not know, and staff actions fail when their audit entry fails.
3. `identity`, when a permission or scope is new. The owner then signs in again; without the new name in the token even the owner is refused.
4. The services with `edge`, then the apps. S2 to S5 need their long list in one call (shop.md, section 5); add the contexts of the staff step of the same round.

| Round | Contexts of the staff and money steps |
|---|---|
| 1 | P1: `audit`, `identity`, then `growth edge`, then `admin`. F and M1: `platform`, then `growth messaging buyer` |
| 2 | P2: `audit`, `identity`, then `edge admin`. M2 and M3, one release: `platform`; in `dev` `payment`, then `identity growth ordering community edge seller admin`; to `staging` `identity growth ordering payment community edge seller admin` in one call (order rule: `payout-after-returns`). S1: `platform`, then `audit identity shop edge admin` in one call, because the scenarios of `shop` need the new `edge` |
| 3 | P3: `audit`, `identity`, then `ordering edge admin` |
| 4 | P5: `identity`, then `edge admin` |
| 5 | P6: `identity`, then `payment growth edge admin` |
| 6 | S3b alone. Then P4: `identity`, then `catalog community edge admin seller` |
| 7 | P7: `identity`, then `community edge admin` |
| 9 | P8: every context that still checks `admin` |

F is healthy in dev and staging before S2a starts. The gates before S3a and S3b merge are in shop.md, section 5.

**Stop and measure after S3b:** files, days, memory of both environments. If the cost of a service is too high, the next areas become packages first.

## 5. After round 9

Each entry gets its own plan.

| Order | Service | Takes | Removes a weak spot | Staff permissions |
|---|---|---|---|---|
| 1 | **taxonomy** (context catalog) | Categories with admin writes, then tags from Redis and `seed.py`, then colour and size lists | One vocabulary in four places that nobody can edit; `category_id` is not checked today | `taxonomy.view`, `taxonomy.edit` |
| 2 | **monetisation** (context growth) | Plans, subscriptions, ads; about 7,600 Go lines with tests | An outage of `promotion` stops every new listing | `plan.*`, `ad.*` |
| 3 | **cases** (context community) | Disputes, then support requests, reports, reasons and prohibited terms | Disputes and reports sit beside reviews and wishlists with another need for access | `dispute.*` and `report.*` keep their names; `support.*` is new |

Packages in their present service, each a small change with a table, dates of validity, a screen and a permission: shipping rates and carriers (`order`),
commission and payout rules (`payment`), return policy (`order`), legal documents (`identity`), message templates (`notification`), programmes, xu rules
and banners (`promotion`). `logistics` becomes a service with the first real carrier.

F8, C2 and B4 of `plans/context-deploy` touch the files of every split and come after them.

## 6. Risks of running both together

- **Tests of the seeded admin.** Both tracks rely on the seeded admin keeping every right until P8. P1b adds the new names next to the old ones; a test pins that the owner
  holds the whole catalogue.
- **E2e on staging takes the full suite** in rounds 3 to 8, because almost every context moves. The gate allows 20 minutes.
- **Nothing here was run.** The defects and both designs come from reading code. The risks of each half are at the end of its file.
