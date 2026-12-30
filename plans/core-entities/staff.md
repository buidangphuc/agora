# Staff rights and the admin app: design and steps P

Part of [plan.md](plan.md), which holds the goal, the common rules and the order of all steps. Paths are relative to the repository root.

**Goal.** The owner of the marketplace gives a group of people a small set of rights, for example "run vouchers". A member of that group signs in to
the admin app, sees only the pages of that group, and every service refuses everything else.

**Recommendation in five lines**

1. Groups of staff with a set of permissions that the owner picks. The list of permissions is code, the groups are rows.
2. A package `staff` inside `identity`, not a new service.
3. Permissions travel in the `scopes` claim that exists today. The owning service decides; the gateway checks first wherever a call is for staff only.
4. One admin app. Menu, start page and page guard come from one list of areas.
5. Areas move one by one. Until an area has moved, only the owner can use it, so nothing opens by accident.

Rights of a seller's own employees are out of scope (section 9). The split of services is in plan.md.

## 1. Today

### 1.1 Roles, token, checks

| Fact | Evidence |
|---|---|
| Four roles in code. `admin` holds 13 scopes: the seller scopes, `admin`, `order.admin`, `promotion.admin`, `eval.label`, `eval.admin` | `contexts/identity/identity/internal/authz/scopes.go:6-11`, `:37-42` |
| A user has a list of roles in the row `users.roles`; no table for groups or permissions | `contexts/identity/migrations/identity/0001_init.up.sql:1-22` |
| Scopes are computed and signed in three places: sign-in, refresh, and `BecomeSeller` | `internal/identity/auth.go:419-423`, `refresh.go:120-124`, `become_seller.go:64-65` (all in `contexts/identity/identity`) |
| The token lives 1 hour; the admin cookie 30 minutes, its refresh cookie 8 hours | `contexts/identity/identity/internal/config/config.go:36`, `packages/web/session/src/config.ts:41-50` |
| The gateway verifies the token without a call to identity and refuses a revoked session (`sid`) | `edge/gateway/internal/edge/forward.go:138-147` |
| A revoke reaches the gateway through Kafka in under 5 s by design; without Kafka it is not enforced and the token lives until it expires | `docs/adr/0003-auth-model.md`, addendum "session binding" |
| The gateway gates 49 procedures by one scope each: 33 `admin`, 7 `promotion.admin`, 6 `eval.admin`, 2 `eval.label`, 1 `ai:use` | `edge/gateway/internal/edge/policy.go:28-78` |
| Services check again. A scope match is exact: `admin` does not imply `order.admin` | `packages/go/pkg/auth/auth.go` `RequireScopes`; test `TestRequireScopesExactMatchNoAdminBypass` |
| Services trust the forwarded principal; only the network keeps others away | `docs/adr/0010-service-zero-trust.md` |
| The first admin comes from `SEED_ADMIN_*`. No RPC creates a second one | `internal/identity/auth.go:504-532`, `internal/app/app.go:162-166` |
| `CreateLabeler` is the only way an admin creates an account with a role: one-time password, forced change, audit first | `internal/identity/create_labeler.go:18-65` |
| `BecomeSeller` refuses only the role `labeler`; hand-off to another app refuses only accounts that are not active | `internal/store/users_grantseller.go:44`, `internal/identity/handoff.go:80-82` |
| Suspending a user revokes all sessions in the same transaction. An admin cannot be suspended by anybody | `internal/store/users_pg.go:226-247`, `:388-389`; `internal/identity/enforcement.go:113-117` |
| "Per-permission ACLs" are listed as open and not planned | `docs/adr/0003-auth-model.md:109` |

Two consequences for this plan:

- **The voucher RPCs need `admin` and `promotion.admin` together** (`contexts/growth/promotion/internal/rpc/common.go:102-104`), and a spec scenario
  fixes that `promotion.admin` alone is refused (`openspec/specs/promotion-access-control/spec.md:75-93`). So a voucher team is impossible today
  without giving it everything. The same pair is in `order` (`rpc/cod_flag.go:28`, `rpc/saga.go:76`).
- **The audit rule hangs on the scope name**: "every call by a caller holding the `admin` scope is audited", others never are (`AGENTS.md:104`,
  `contracts/platform/audit/v1/audit.proto`). In calls shared by sellers and admins the scope picks the audited branch (`contexts/ordering/order/internal/rpc/order.go:64-73`,
  `contexts/payment/payment/internal/rpc/payment.go:241`). If a right gets a new name and the branch does not follow, staff act without a trace.

### 1.2 The admin app

- One menu of ten items for everybody with `admin`; a labeler sees only `/label` (`apps/admin/src/components/shell/nav.ts:13-24`, `:33-42`).
- The guard is written three times: the layout asks for `admin` (`src/app/admin/layout.tsx:21`), each page asks again (voucher and campaign pages for
  `admin` + `promotion.admin`), each server action asks again.
  The middleware has a special case for labelers only (`src/middleware.ts:49-62`, `src/app/labelerGuard.ts`).
- Two pages exist but are in no menu: `/admin/eval/batches`, `/admin/eval/labelers`.

| Page | RPCs | Scope today (gateway / service) |
|---|---|---|
| `/admin/cockpit` | `GET /api/admin/metrics`, six analytics reports, `GetAccountStats` | `admin` / `admin` |
| `/admin/listings` | `ListModerationQueue`, `ModerateListing`; `ListReviewItems`, `ResolveReviewItem` | `admin` / `admin`; `eval.admin` / `eval.admin` |
| `/admin/cases`, six tabs | reports, moderation queue, disputes, KYC, held referral rewards, COD flags | `admin` / `admin`; COD flags in `order`: `admin` + `order.admin` |
| `/admin/reviews` | `ListReviews` (public), `ListHiddenReviews`, `HideReview`, `UnhideReview` | `admin` / `admin` |
| `/admin/payouts`, `/admin/payouts/refunds` | `ListPayouts`, `ResolvePayout`; `ListProviderRefunds`, `ResolveProviderRefund` | `admin` / `admin` |
| `/admin/users` | `ListUsers`, `SetUserStatus` | `admin` / `admin` |
| `/admin/audit` | `QueryAuditLog` | `admin` / `admin` |
| `/admin/vouchers`, `/new`, `/[code]` | `ListVouchers`, `GetVoucher` (both open), `CreateVoucher`; `UpdateVoucher`, `DeactivateVoucher`, `DeleteVoucher`; `GetXuLiability` | open or `promotion.admin` / `admin` + `promotion.admin` |
| `/admin/campaigns`, `/new` | `CreateCampaign`; `ListCampaigns`, `UpdateCampaign`, `CancelCampaign` | none at the edge for create, else `promotion.admin` / `promotion.admin` for create, else both |
| `/admin/plans` | `ListPlans` (open), read only | page guard only |
| `/admin/eval/*`, `/label` | `CreateBatch`, `CreateLabeler`; `NextTask`, `SubmitLabel` | `eval.admin`, `admin`; `eval.label` |

`/admin/cases` mixes the work of five teams on one page. It has to be taken apart.

**There is no order page**, and no RPC behind one: `order` lists only the caller's own orders (`ListBuyerOrders`, `ListSellerOrders`,
`contracts/platform/order/v1/order.proto:215-216`). An admin can read or change one order when the id is known (`rpc/order.go:361-367`), but the
admin app has no screen for it; only the order page of the seller app lets an admin in (`apps/seller/src/app/seller/orders/[id]/data.ts:30`).

## 2. The model

| Word | Meaning | Where it lives |
|---|---|---|
| Permission | One thing a person may do, `<object>.<verb>`, for example `voucher.edit` | Code: the catalogue |
| Area | A set of pages that belong together, for example "Khuyến mãi" | Code: the list in the admin app |
| Staff member | An account of a person who works for the platform | Row in `users` with the role `staff` |
| Group | A team with a name and a set of permissions | Rows |
| Owner | Holds every permission, manages staff. The role `admin` of today under a clearer name on screen: "Chủ sàn" | Role in `users.roles`, as today |

Rules:

1. A person's rights are the union of the permissions of their groups. No right is given to a person directly, and there is no "deny". The answer to
   "why can An do this?" is always a group.
2. A group with the permissions of several areas is allowed. An "area admin" is a group with all permissions of that area, not a new idea.
3. A staff account is separate from a shopping account: the role `staff` is never combined with `buyer` or `seller`, and `BecomeSeller` and hand-off refuse it. *(Decided, plan.md section 2.)*
4. `staff.manage` belongs to the owner. Identity refuses a group that contains it, a service-only scope or an unknown name; the check is on the server, not
   only on the screen. So nobody can raise their own rights. *(Decided, plan.md section 2.)*
5. At least one active owner always remains.
6. The role `staff` itself carries what a visitor may read (`listing.read`, `search:read`, later `shop.read`) and nothing else. Without it a signed-in member could read less than an
   anonymous visitor (`PUBLIC_SCOPES`, `edge/gateway/internal/config/config.go:65`), and pages that show a product or a shop name would be refused.

### 2.1 Tables in `identity_db` (migration `0002`)

```
staff_groups            id, name (unique, case-insensitive, among groups in use), description, created_by, created_at, archived_at
staff_group_permissions group_id, permission                 PK (group_id, permission)
staff_group_members     group_id, user_id, added_by, added_at PK (group_id, user_id)
```

A permission that the code no longer knows is ignored when a token is made, and shown as "không còn dùng" on the group screen.

### 2.2 The catalogue is code

A permission means something only where a service checks it, so a row that somebody can add on a screen would be a right without effect. The catalogue
follows the audit catalogue: one file `contracts/testdata/staff-permissions.json`, constants in `packages/go/pkg/staffperm`, Vietnamese labels in the
admin app, and contract tests that compare the three (the pattern: `contracts/testdata/audit-catalogue.json`, `packages/go/pkg/auditx/catalogue_test.go`,
`apps/admin/src/features/admin/domain/auditCatalogue.contract.test.ts`).

**A screen offers a permission only after its check has merged.** From step P2 on, the catalogue entry and the check are one PR; in step P1 the screen comes last.

### 2.3 How fine

Three verbs, no more:

- `view`: see lists and details
- `edit`: create and change things in daily work, without a money or account decision
- a named verb where the action decides about somebody's money, account or documents: `decide`, `refund`, `set_status`, `force_cancel`, `open_document`

A permission that changes something needs its `view`; identity refuses a group without it. A new permission is added only when two groups would really
differ in it. Not per field, not per button.

Names follow the business object, not the service. `dispute.decide` keeps its name when disputes move from `engagement` to `cases`.

Fixed now: the four voucher and campaign permissions and the row for orders. The other rows are a sketch and are settled when their area moves.

| Area (menu) | Permissions | Service today |
|---|---|---|
| Khuyến mãi | `voucher.view`, `voucher.edit`, `campaign.view`, `campaign.edit`, `referral.view`, `referral.decide` | promotion, referral |
| Đơn hàng | `order.view`, `order.edit` (status, shipment), `order.force_cancel`, `return.view`, `return.decide`* (can end in a refund), `cod_flag.view`, `cod_flag.decide` | order |
| Kiểm duyệt | `moderation.view`, `moderation.decide`, `report.view`, `report.decide`, `review.view`, `review.hide` | listing, engagement |
| Xác minh người bán | `kyc.view`, `kyc.open_document`*, `kyc.decide` | verification |
| Tài chính | `payout.view`, `payout.decide`*, `refund.view`, `refund.decide`*, `payment.view`, `payment.refund`*, `wallet.view`, `xu.view` | payment, promotion |
| Chăm sóc khách hàng | `dispute.view`, `dispute.decide`* (can end in a refund) | engagement |
| Người dùng | `user.view`, `user.set_status`* | identity |
| Số liệu | `insight.view` | gateway, analytics, identity |
| Chất lượng AI | `eval.label`, `eval.admin` (names stay) | eval |
| Hệ thống | `audit.view`*, `staff.manage` (owner only) | audit, identity |
| Cửa hàng | `shop.view`, `shop.suspend`* | shop (S1, page in S2b) |
| Gói | `plan.view` | promotion (P8), later monetisation |
| Later, with their service | `taxonomy.*`, `support.*` | plan.md, section 5 |

`*` = sensitive: the screen marks it and asks for a confirmation when it is given.

These names must not collide with the service-only scopes (`order.read`, `audit.write`, ...). The test `TestServiceOnlyScopesGrantedToNoRole` is
extended to the catalogue.

### 2.4 Three models compared

| | A. Fixed roles per area in code | **B. Groups, the owner picks permissions** | C. Policy engine (OPA, Cedar, OpenFGA) |
|---|---|---|---|
| "One group runs vouchers" | A role `voucher_team` in `scopes.go` | A group made on a screen | A policy or relation |
| A new team, or one more right for it | Code change and release each time | A minute on the screen | A rule edit plus its tests |
| "Only disputes about electronics" | No | No | Yes |
| New parts to run | None | Three tables, two screens | An engine, its data feed, a call or a sidecar per service |
| Fit with ADR-0003 (the edge decides from the token alone) | Yes | Yes | Not with a call per request |

For the voucher team alone, A is much smaller: one role in `scopes.go` and the same change in `promotion`.

**B.** A fails on the owner's own words, "sẽ có rất nhiều quyền nhỏ": each new mix is a release. C pays off when rights depend on the single row (this
category, this region, this shop). No example needs that. If one comes, the owning service can filter by a value of the group; B does not block it.

### 2.5 Second person

What exists: a seller asks for a payout and an admin decides, so two people already act; a reviewer cannot decide on their own KYC file
(`contexts/identity/verification/internal/rpc/verification.go:261`). Where one person alone can move money: `RefundPayment`,
`ResolveProviderRefund` with "paid by hand", a return set to refunded (`contexts/ordering/order/internal/order/transitions.go:100`), a dispute decided for the buyer, and a platform
voucher with a large budget.

Recommendation: first separate the rights, no approval flow now. A general approval engine is not planned. When it is wanted, the service that owns the
money gets a state "waiting for a second person" for that one action, and the rule is "not the person who asked". That is step P9. *(Decided, plan.md section 2.)*

### 2.6 How a right ends

| Event | Effect |
|---|---|
| Person leaves a group, or a group loses a permission, or a group is archived | All sessions of the persons concerned are revoked in the same transaction. They sign in again and get the smaller set |
| Person leaves the company | `EndStaff`: leaves all groups, status `banned` with the reason `employment_ended`, sessions revoked. The owner can undo it with `RestoreStaff`; the person then starts without groups. The row stays, because the audit log names it |
| Person gets a right | Works at the next token refresh or sign-in. The screen says so |
| Account has any status but `active` | No staff permission in the token. New rule in step P1b: today `ScopesForUser` removes only `listing.write` from a restricted account (`internal/authz/scopes.go:92-111`) |

End dates for a membership ("cover for two weeks") are left out.

### 2.7 Why inside `identity`

By the rule of ADR-0020. For a new service: another rate of change, another security need. Against, and stronger: one transaction joins the membership, the
revoked sessions and their outbox rows; the token is signed from these rows at each sign-in and refresh, so a separate service would add a call to
every sign-in, and its outage would lock out all staff. The package `staff` has its own tables and its own gRPC service, so it can move out later.
This is recorded in an ADR that also amends the open list of ADR-0003. It is ADR-0027; ADR-0026 of the shop comes before it.

## 3. Where the check happens

1. **Service: decides.** Each handler asks for its permission, exactly as today. In calls shared with sellers the staff branch hangs on the
   permission, and the same condition switches on the audit write.
2. **Gateway: first gate.** `adminProcedures` maps each staff-only procedure to its new permission. It stays one scope per procedure and pinned by a test.
   Calls shared with buyers or sellers have no gate there, today and later: `CreateVoucher`, `CreateCampaign`, `RefundPayment`, `GetPayment`, `GetWalletBalance`,
   `ListLedgerEntries`, `GetOrder`, `UpdateOrderStatus`. For them the service is the only check.
3. **App: comfort only.** Hiding a menu item or a page protects nothing. Two reads are open to everybody already: `ListVouchers` and `GetVoucher`
   have no scope check (`contexts/growth/promotion/internal/rpc/voucher.go:133-147`, `:188-198`), so `voucher.view` guards the page, not the data. That is
   acceptable: platform vouchers are public.

**Token size.** Computed for an RS256 token with a 2048-bit key and names as in 2.3:

| Token | Permissions and scopes | Bytes |
|---|---|---|
| Admin today | 13 | 891 |
| Voucher team, without the visitor scopes | 2 | 698 |
| Owner while areas move (all new names plus old scopes) | 47 | 1,609 |
| Owner with the planned later areas | 49 | 1,625 |
| Twice that | 98 | 2,722 |

A browser cookie holds about 4,096 bytes with its name. If the list ever comes near that,
the token carries the group ids and the gateway expands them; not before.

**Speed of a removal.** Under 5 s, the design value of the session denylist. With Kafka down, or for
seconds after a gateway restart while it reads the topic, the old token still works until it expires. Tokens of staff **and of the owner** therefore live **15 minutes** instead of
60, at all three signing places; this also bounds how long a new right takes to arrive. The denylist entry keeps today's longer lifetime, which covers it.

**Races to close**, each with a store test:

- *Sign-in against a removal.* Sign-in reads the user before it creates the session (`auth.go` `issue`), so a removal in between would sign the old rights into a new session.
  The session insert already locks the user row `FOR SHARE` (`internal/store/session.go:188-191`). Roles **and** permissions are read inside that transaction, in a second
  statement after the lock (one joined statement could return rows from before the wait). Every change of rights takes `FOR UPDATE` on the users concerned.
- *Group change against a new member.* A group change locks the group row first (`FOR UPDATE`; adding a member takes `FOR SHARE`), then the members in the order of their ids.
- *Refresh* is safe when it reads the groups after the rotation: a later removal revokes the same `sid`.

## 4. The admin app

**One app.** One app per team would mean, for each team, an image, a host, cookies, a chart entry and a place in three release files, and a person in two teams would
sign in twice. ADR FE-0006 split the apps by audience and risk; staff are one audience on one closed host. What one app costs: a build error in one area
stops the release of all, and every area's client code is on the host. Both are acceptable, because the data stays behind the services.

**One list drives everything**: `apps/admin/src/domain/areas.ts` with area, page, path, label and permission. From it come

- the menu, grouped by area, showing only pages the person may open;
- the start page: `/admin` sends each person to the first page they may open, not to the cockpit;
- the guard in the middleware: an `/admin` path that is not in the list is refused. This replaces the labeler special case;
- `requirePermission(...)` in pages and server actions instead of the copied `includes("admin")`;
- a test that reads all `page.tsx` files and fails when one is missing in the list.

Sign-in, `/`, the forced password change and the login page all send people to that start page. Today a person without `admin` goes to `/label` after the password change
(`apps/admin/src/features/auth/changePasswordActions.ts:127`), which would refuse a voucher member at the first sign-in.

Someone without any permission sees "Tài khoản chưa được giao quyền". Buttons without the permission are not drawn; a detail page with `view` only is read only.
Paths stay under `/admin/...`, so links and page objects keep working.

### Page map

**Bold** = missing today. "RPC" = also needs a new RPC.

| Team | Pages |
|---|---|
| Voucher and campaigns | Vouchers: list, new, detail. Campaigns: list, new. Held referral rewards (from `/admin/cases`) |
| Orders and returns | **Orders: search and list** (RPC). **Order detail** with status, shipment, money state, returns, force cancel. **Returns queue** (RPC). COD flags (from cases) |
| Moderation | Listing queue (one, today it is in two places). Reports (from cases). Reviews |
| Seller verification | KYC queue and files (from cases) |
| Finance | Payout requests. Refunds at the provider. Xu liability (from the voucher page). **Seller wallet and ledger** and **payment lookup and refund** (RPCs exist, but only by exact id: no search) |
| Customer care | Disputes (from cases). **Customer page**: account, orders and disputes of one person, each part shown only with its own permission (RPC: `ListDisputes` filters by status only) |
| Users | Users and their status |
| Data | Cockpit and insight panels. *Two permissions later if operations and business really separate* |
| AI quality | Labelling batches (today in no menu), review items (from the listing page), `/label`. Labeler accounts go to the staff screen: creating an account is `staff.manage` |
| System | Audit log. **Staff. Groups** |
| Taxonomy, plans and ads, shops, support | With their services. `/admin/plans` stays read only until then |

### Staff and group screens (owner only)

- **Nhân viên**: list with name, groups, status, last sign-in. "Thêm nhân viên": phone or email, name, groups; shows the one-time password once. Detail: change groups,
  new one-time password, end employment, link to this person's audit entries.
- **Nhóm quyền**: list with members and areas. Detail: name, permissions by area as checkboxes (sensitive ones marked, `view` ticked along), members. Before
  saving it shows what changes and how many people must sign in again. Templates "Đội voucher", "Đội đơn hàng" fill the checkboxes; they are not stored.

### Audit of every grant

New actions, audit first and fail closed like the others: `staff.create`, `staff.end`, `staff.restore`, `staff.set_groups`, `staff.reset_password`, `staff.set_owner`,
`staff_group.create`, `staff_group.update`, `staff_group.archive`. Target types: `user` and the new `staff_group`. The entry holds the added and removed permissions or group ids and, for a group, the number of members,
never a phone number or a password.

The rule in `AGENTS.md` section 3 and `audit.proto` changes from "a caller holding the `admin` scope" to "a call allowed by a staff permission or by the owner's right".
Order details show a buyer's address and phone, so a staff read of one order is audited (`order.staff_view`), as opening a KYC file is today.

## 5. Contract, spec and test changes

- **Contract, additive.** `platform.identity.v1.StaffService`: `CreateStaff`, `ListStaff`, `SetStaffGroups`, `CreateStaffGroup`, `ListStaffGroups` (step P1);
  `UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword`, `SetOwner` (step P2). `platform.order.v1.OrderService`: `ListOrdersForStaff`, `ListReturnsForStaff` (step P3).
  A user filter on `ListDisputes` (step P7). The files `audit-catalogue.json` (P1a) and `staff-permissions.json` (P1b).
- **Specs.** New: `staff-access`, `admin-area-navigation`. Changed: `promotion-access-control`, `edge-route-policy`, `promotion-admin-audit`, `audit-access-control`, then the spec of
  each area as it moves. 75 spec files name the scope `admin` in code marks; most only say "the seeded admin" and stay true. *(Found with a text search, not read one by one.)*
- **Tests that change on purpose.** The pinned policy set (`edge/gateway/internal/edge/policy_test.go`), `authz/coverage_test.go`, `promotion_admin_scope_test.go`, the nav and layout tests of the admin app.
- **E2e.** The present scenarios sign in as the seeded admin, who stays the owner with every right, so they should pass unchanged. New: one scenario file for staff in step P1, The labeler scenarios need `/label` to stay the start page of a labeler. Then per area one scenario "the team can, another team cannot".

## 6. Steps

Each row is one PR. Step P1 is one OpenSpec change in four PRs: a contract change is its own PR (`AGENTS.md` rule 4), and the owner of today must keep working between
the merges. The voucher team exists when P1d has merged. S is up to about 300 changed lines, M up to 1,000, L above; estimates.

| Step | Content | Size | Done when |
|---|---|---|---|
| **P1a** | Contract: `StaffService` with 5 RPCs, the audit actions of step P1. No behaviour | S | `make contract-check`; the audit catalogue tests |
| **P1b** | `identity`: ADR, tables, package `staff`, permission file, role `staff`, permissions in the token at all three signing places, 15-minute token, revoke on removal, no permission unless `active`. The owner's token gets every name of the catalogue (the four voucher and campaign names and `staff.manage`), derived from it, **next to** the old scopes, so later entries reach the owner without another change. `BecomeSeller` and hand-off refuse staff; `account_stats.go:13` no longer counts staff as customers. Gateway routes for `StaffService`, gate `staff.manage` | L | Store tests for the races of section 3; a group with `staff.manage`, a service-only scope or an unknown name is refused; a restricted member has no permission in the token, only the visitor scopes; a member without a group can read a product; the owner's present e2e stays green |
| **P1c** | `promotion` and the gateway policy ask for the new names, by the table below | S to M | One table test over all promotion RPCs and the callers voucher team, campaign team, owner, seller; the audit writer is called for each staff mutation |
| **P1d** | App: `areas.ts`, menu, guard, start page, voucher and campaign pages, the xu card only for the owner, plain screens for staff and groups (create, list, change a person's groups). The e2e scenario is written first | M to L | **E2e:** the owner creates the group "Đội voucher" with `voucher.view` and `voucher.edit`, and a member. The member signs in, changes the password, lands on the vouchers, sees one menu item, creates and stops a voucher. `/admin/users` and `/admin/campaigns` show "Không có quyền"; `ListUsers`, `ListCampaigns` and `ResolvePayout` with the member's token answer 403. The owner takes the group away: the next call answers 401 within 10 s. The audit log has every grant |
| **P2** | Staff management complete: change and archive a group, end and restore employment, new one-time password, second owner, last-owner rule. `SetUserStatus` refuses staff. An owner or staff member cannot request deletion of the account (today nothing stops the only admin, `internal/store/account_deletion.go:51-79`) | M | Removing a permission from a group with 3 members revokes exactly their sessions; two parallel removals leave one owner; each refusal has a test |
| **P3a, P3b** | **Orders and returns.** Contract, then `order`: staff lists with filters (id, status, seller, buyer, date), `order.*` and `cod_flag.*` instead of `admin` + `order.admin`; three new pages, COD flags move. `return.decide` is asked for returns, not `order.edit` | S, L | E2e: an order team finds an order it does not know, changes its status, handles a return, and cannot open vouchers. Audit entries for the change and the opened order. The lists use an index (plan of the query in a test) |
| **P4** | **Moderation**: listing queue, reports, reviews in `listing` and `engagement`; the two queues become one | M | E2e: team can, other team cannot; the audited branches still write |
| **P5** | **Seller verification and users.** Users (`user.view`, `user.set_status`) in `identity`, because the customer page of P7 needs them. Verification in `verification`, and its second gate in the gateway (`edge/gateway/internal/edge/verification.go:86`) | S | Same; `kyc.view` without `kyc.open_document` sees the queue but gets 403 for a file |
| **P6** | **Finance**: `payment.*`, `payout.*`, `refund.*`, `wallet.view`; wallet and payment lookup, xu page. Also the checks in `GetPaymentAttempt`, `GetOrderSettlement`, `ProcessMockPayment` | M | Same; `payout.view` alone cannot decide; the service path with `payment:write` still works |
| **P7a, P7b** | **Customer care**: contract (user filter), then disputes and the customer page. `GetDispute` and `ListOrderDisputes` ask for `engagement:read` before the admin check (`contexts/community/engagement/internal/rpc/disputes.go:86`, `:138`); `dispute.view` must satisfy both | S, M | Same; the customer page hides the parts the person has no permission for |
| **P8** | **The rest and the clean-up**: referral, insights, AI quality, audit log, plans, ads. New names: `referral.view`, `referral.decide`, `insight.view`, `audit.view`, `plan.view` (guards `/admin/plans`; monetisation comes later and reuses it). `ad.edit` was dropped by the owner on 2026-12-30, because staff have no ad screen: the admin branch of the ad RPCs goes. The scopes `admin`, `order.admin` and `promotion.admin` disappear, `/admin/cases` goes, its links redirect. Places outside the policy map are listed below | M to L | A test fails on any check of the scope `admin` for a user token in services, gateway and app |
| **P9** | Not now (decided): second person for the named money actions | M | The person who asked cannot approve |

**Promotion in P1c**

| RPC | Allowed with | Audited |
|---|---|---|
| `CreateVoucher` for the platform, `UpdateVoucher`, `DeactivateVoucher`, `DeleteVoucher` | `voucher.edit` | always |
| `CreateVoucher` for a shop | `listing.write` only. Today `promotion.admin` alone is enough (`rpc/common.go:110-119`), so a plain rename would let staff create a shop voucher with themselves as the seller | when the caller also holds `voucher.edit`, as today for the owner |
| `CreateCampaign` | `campaign.edit` (staff branch) or `listing.write` (seller branch) | staff branch |
| `ListCampaigns` / `UpdateCampaign`, `CancelCampaign` | `campaign.view` / `campaign.edit` | mutations |
| `CreateAdCampaign`, `ListMyAdCampaigns`, `PauseAdCampaign`, `ResumeAdCampaign`, `GetXuLiability` | unchanged: old names, until step P6 (xu) and step P8 (ads) | as today |

`requireSeller` serves both `CreateVoucher` and `CreateCampaign`; it is split so that `voucher.edit` does not open campaigns.

**Checks of `admin` outside the gateway's policy map** (step in brackets): cockpit REST `edge/gateway/internal/edge/cockpit.go:161` (P8), live room `ops:` `realtime.go:141` (P8), analytics
`requireSellerAccess` `contexts/analytics/analytics/internal/rpc/handler.go:106-119` (P8), audit of an admin's own deletion request and cancel `contexts/identity/identity/internal/rpc/privacy.go:179`, `:217`
(P2: the request is refused for staff and owner before any write, so its audit branch goes; the cancel of a request that is already pending keeps its audit under "staff or owner"), `requiredScopes` in `packages/web/session/src/config.ts:47` (P1d). The `admin` scope of the API keys of `ai`
(`contexts/ai/ai/app/api/v1/ai/router.py:113`, `:124`) is another thing and stays; its gRPC checks (`app/transport/grpc/scopes.py:17`) move in step P8.

The order, also against the steps of the shop, is in plan.md, section 4. P1 is the only step whose parts must follow each other without anything in between.

**Why step P1 is safe while the other areas have not moved.** Every other service still asks for `admin`, and a staff token never holds it. The default is refusal.

**Merge and release order**: `identity` (P1b) before `promotion` and gateway (P1c), or the owner is refused on every voucher write. Between the two, a signed-in owner needs a new token: sign in again, or wait up to
one hour for the last old one. The old names leave in step P8.
The migration only adds tables; an older `identity` does not know the role `staff` and gives it no scope.

## 7. Calls made in this plan

A builder may rely on these; the owner can object.

- `voucher.edit` can still stop or change a shop's voucher, because the RPCs make no difference today (`internal/voucher/voucher_lifecycle.go` `UpdateVoucher`).
- Editing or deleting a seller's listing as an admin (`contexts/catalog/listing/internal/rpc/listing.go:448-454`) gets no permission: moderation takes a listing down instead. Step P4 removes it, and with it the admin branch in
  the seller app (`apps/seller/src/app/seller/[id]/edit/page.tsx:38`, `apps/seller/src/app/seller/orders/[id]/data.ts:30`).
- The role `labeler` stays a fixed role outside the groups. `CreateLabeler` stays with the owner (`staff.manage` from step P8), so the AI team cannot create accounts.
- A phone number or email belongs to one account. Someone who already shops with it needs another one for work; the screen says so.
- **Accepted leak:** identity does not know which app a sign-in is for. A staff member who types the work account into the buyer site gets the same token in that site's cookie, and can place an
  order, because an order needs only a signed-in user (`contexts/ordering/order/internal/rpc/checkout.go:22-31`). It is the same for the admin of today.
- The first owner still comes from `SEED_ADMIN_*`.

## 8. Risks and what is unproven

- **A forgotten audit branch.** The dangerous mistake of steps P3, P4 and P6. Each step has a table test: for every staff permission of a mutation, the audit writer was called.
- **Step P1 has value only at its end.** P1a to P1c change nothing the owner sees.
- **One-time passwords** are shown to the owner and passed on by hand, as for labelers. No second factor for staff.
- **Services trust the forwarded principal** (ADR-0010). Smaller rights do not change that.
- Not measured: the 5 s of the denylist in this environment; the size of the seeded data for the order lists; whether all present e2e scenarios stay green in step P1 (no scenario was found that depends on `promotion.admin`; none was run); grants and chart values for the new tables.

## 9. Left out

- Rights of a shop's own employees. **Could the model serve them later?** The idea yes, the tables no. Groups, a catalogue in code and "union, no deny" fit. But a shop right always belongs to one shop, so a row and the
  check need a `shop_id`, the seller and not the platform owner grants it, and one person may work for two shops, which a flat list in the token cannot say. The place is the one function `canManage(principal, shop)` in shop.md, section 4.2, with
  a membership table in `shop`. The catalogue pattern and the permission checkboxes can be reused.
- Rights by category, region or amount; a policy engine; end dates for memberships; group leads who add members (only the owner gives rights).
- Sign-in with a company account, second factor, an address allow-list for the admin host (`BACKLOG`, package C3).
- An audit log that shows a team only its own area; how long the log is kept (question DL-19 to the lawyers).
- Chat reading and support requests for customer care: no RPC exists, and support comes with `cases`.
