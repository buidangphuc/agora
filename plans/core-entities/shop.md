# Shop: design and steps F, M and S

Part of [plan.md](plan.md), which holds the goal, the common rules and the order of all steps.

## 2. Decisions of the design

| Topic | Decision | Reason |
|---|---|---|
| Place | New context `shop` (`contexts/shop/shop`, port 50068, `shop_db`, `platform.shop.v1`) | Own release file, rollback and responsible person. In catalog, an unhealthy shop would roll back listing and search |
| `seller_id` | Stays and means "user id of the owner". Money, KYC, bans, follows, vouchers, reviews and chat keep it | One owner has one shop now, so a second id there has no reader; there is no real data, so waiting costs nothing |
| `shop_id` | New UUID, never the user id. On shop, listing, bundle, cart line, order and the search document | These rows say which shop sells. Staff and several shops both need exactly this |
| Several shops later | One unique index on `owner_id` forbids it. No RPC assumes that owner and shop are the same | Dropping the index is allowed only after checkout, vouchers, follows, reviews and chat go by `shop_id` |
| Creation | The seller creates the shop during onboarding. `listing` refuses a listing without a shop | A shop made by the system has no name and no place. Identity does not call `shop`, so becoming a seller still works when `shop` is down |
| Status | Two facts: `closed_by_owner` and `suspended` (by staff with `shop.suspend`, audited). The status is derived, suspended first | A shop can stop while the person still buys, and an owner cannot lift a suspension by closing and reopening |
| Ban of a user | Keeps its present path identity to `listing`. `listing` holds products for two separate reasons: account, shop | If the ban went through `shop`, an outage of `shop` would leave the goods of a banned seller on sale |
| Featured products | Stay in `listing`, in a table `featured_listings` | They need the listing's owner and the plan limit. In `shop` they would create a call cycle |
| Name of a shop | `shop` is the only source and nobody stores a copy. Screens look it up; the fallback is "Shop #...", never the personal name | Today chat shows the profile name and notification the shop name for the same message |
| Erasure | The shop and its images are deleted. `shop` and `listing` react to `UserErased` on their own, each with its own marker, and repeat until they succeed | One transaction is cut; no order between the two is needed |

## 3. Fixes

### Package F: waits for nothing

One PR together with M1, red test first for each. Released and healthy in dev and staging before S2a starts.

| # | Defect on main | Fix | Check |
|---|---|---|---|
| F1 | Notices of a rejected or banned listing carry no reason. `notification` reads `reason_code`, which nobody sets (`notification/internal/events/listing_decision.go:26,52`; `listing/internal/events/identity.go:115-121`) | Read the enum, also in the check for `seller_enforcement`, and label every value. The deprecated field stays in the contract | The real event of `listing` for each reason gives a Vietnamese label |
| F2 | A banned seller is still charged for the plan (`promotion/internal/consumer/renewal.go`) and the ads still take slots (`store/sponsored.go:218-250`) | `promotion` stores the account status with its time, from `UserStatusChanged`, in a consumer group of its own that starts at the beginning of the topic. Both halves of a renewal check it under the seller lock. Banned: the plan ends without a charge. Suspended: no charge while suspended. Both: no ads | A ban between the two halves leaves no ledger entry; a ban sent before the first start is applied; an older event changes nothing; the next bidder gets the slot |
| F3 | Text and name of an erased user stay in the chat notices of other people (`notification/internal/events/chat.go:54-60`, `store/erase_pg.go:18-22`) | Column `actor_id`; `UserErased` overwrites title and body of these rows and leaves a hashed marker that the chat handler reads. Older chat rows get a neutral text in the migration | No row of B holds text or name of A, also when the chat event arrives after `UserErased` |

### Money fixes (package M)

The rules are decided (plan.md, section 2). M1 is one line and ships with F. M2 and M3 are changes of their own.

**M1.** The product page promises 7 return days, the system gives 15 (`apps/buyer/src/app/(shop)/listing/[id]/page.tsx:300`, `RETURN_WINDOW` 360h). The page says 15.

**M2. Money is held until the order can no longer be returned.** Contracts, `order` and `payment`, a migration in both databases.

- *Defect.* A credit is held for `PAYOUT_HOLD_DAYS` (7) from the payment (`payment/internal/store/ledger.go:293-307`), while the return window starts only at completion. A longer
  `PAYOUT_HOLD_DAYS` is not the fix: an order still on its way can be returned and has no window end yet.
- *`order` decides.* `payment` cannot: no event says that a return was rejected or approved again after a dispute (`order/internal/store/return.go:387-470`, `:573-585`). The lifecycle sweep of
  `order` sends one new event per order, `OrderReturnsClosed`, when the order is completed, its window has ended and no return is open. Open means pending, approved, or rejected less than
  7 days ago (`ReturnClaimWindow`), because the buyer may still go to a dispute. A dispute that lasts longer is an accepted risk of debt.
- *`payment` obeys.* It stores the released orders. A credit without that row is held, found through `payment_transactions.order_id` for a sale and through `reference_id` for the COD share.
- *Present orders.* The sweep also sends the event for every order completed earlier that has no "sent" mark. `payment` is released before `order`.
- *One rule only.* `PAYOUT_HOLD_DAYS` and `PAYOUT_HOLD_WINDOW` go everywhere: config, compose, gitops, e2e, docs. The refusal names a date only when it is known. The change modifies the spec
  `seller-payout-holdback` and ADR-0009.
- *E2e.* The payout helper only places and pays an order (`e2e/tests/e2e/support/plp_support.py:222-243`); it must also ship and complete it and then poll. The payout queue and seller plan
  scenarios depend on it.
- *Side effect.* The same hold decides whether a plan fee can be paid from the wallet (`payment/internal/payment/seller_fee.go:28-34`). See the open question in plan.md, section 2.
- *Checks.* An order on its way, inside its window, with an open return, or rejected yesterday adds nothing to the available amount; a closed one does; an order completed before the release becomes payable.

**M3. Money of a banned seller is frozen.** `payment` and the payout page of the admin app, after M2.

- *Defect.* Every payout already waits for a decision, and a banned person cannot sign in. The gap is a request made before the ban: the decision checks only the balance
  (`payment/internal/store/payout_tx.go:149-153`), the queue does not show the ban, and a service principal may decide too.
- *Fix.* `payment` keeps the account status the way F2 does: status and time, a new consumer group from the start of `identity.events` with its own dead letters, read under the seller lock. For a banned seller
  a new request is refused, and paying out is refused unless staff set `release_banned`, which goes into the audit entry. A service can never do it. The queue row shows `seller_banned`.
- *Limit.* Money that was never requested stays frozen until the ban is lifted. Paying it out without the seller would need an RPC of its own and is not planned.
- *Check.* Request, ban, pay out: refused; with the explicit release: paid and audited; reject: works; a ban sent before the first start is applied.

## 4. Shop

### 4.1 Data

```sql
shops(shop_id, owner_id, name, slug UNIQUE, closed_by_owner, suspended, suspend_reason,
      province_code, ward_code, tagline, banner_key, theme, version, created_at, updated_at)
CREATE UNIQUE INDEX shops_one_per_owner ON shops (owner_id);
erased_owners, processed_events, outbox_events
```

- `listing_db` gains `shops_copy(shop_id, owner_id, status, province_code, version)`, `listings.shop_id`, `bundles.shop_id`,
  `featured_listings(shop_id, listing_id, position)` and `seller_status_applied.account_held`. Today only the time of the last status event is stored,
  not the status (`0001_init.up.sql:139-142`).
- `order_db` gains `shop_id` on `cart_items` and `orders`.
- A slug follows a fixed pattern, is never in the form of a UUID and is not a reserved word.

### 4.2 Contract

- Owner: `CreateShop` (a repeat returns the shop), `UpdateShop` (a patch with the expected version, not today's full replace), `CloseShop`,
  `ReopenShop` (never clears a suspension), `GetShopImageUploadUrl`. Staff: `ListShopsForStaff` (filter by name,
  slug, owner and status, with an index; needs `shop.view`) and `SetShopSuspension` (needs `shop.suspend`), both gated at the gateway and in the service.
- Read: `GetShop` by shop id, slug or owner id; `ListMyShops` (a list from the first day); `BatchGetShops` with separate fields for shop ids and
  owner ids, at most 100.
- `ImportShop(owner_id, ...)` for the command of S2: only `service-listing`, own scope that no role has, not at the gateway, refused for an erased
  owner, removed in S3.
- `ListingService` gets `SetFeaturedListings` and `ListFeaturedListings`, because the storefront message that carries them today goes away.
- Topic `shop.events`: `ShopChanged` with shop id, owner id, status, province and version; `ShopErased`. Never the ward, the reason or the name. A
  command sends all rows again for an empty copy.
- Scope `shop.read`: buyer, seller, admin and `staff`, visitors (`PUBLIC_SCOPES` of the gateway), `service-listing`, `service-notification`; not `labeler`, whose token is pinned to one scope. Scope `shop.write`: seller and admin; every account status that
  drops `listing.write` drops it too. `SetShopSuspension` asks for the staff permission `shop.suspend` from its first day, never for `admin`.
- Every write of the owner passes one function `canManage(principal, shop)`; the suspension does not. Today it compares the owner; staff later changes only this function.
- Ward and suspension reason are returned only to the owner of the shop and to staff with `shop.view`: many sellers send from home.

### 4.3 Who calls whom

`gateway`, `listing` and `notification` call `shop`; `shop` calls only `audit`. No cycle, and nothing new in checkout. Chat stores no shop name: the
screens look it up by the owner of the thread.

`listing` reads its copy when a listing is created. If the copy has no row yet, it asks `GetShop` once (2 s) and passes the answer through the same
function as `ShopChanged`: seller lock, erased marker, version, then hold or restore.

| `shop` is down | Result |
|---|---|
| Browse, search, product page, cart, checkout, payment | Work; the name falls back to "Shop #..." |
| Ban of a user | Works as today |
| Edit, stock, new listing of a known shop | Work from the copy |
| New shop, shop page settings, first listing of a new shop | Fail with a message, can be repeated |
| Erasure | `listing` erases now, `shop` when it is back |

### 4.4 A listing can be on sale only if

the shop is active and the account is not held. One function decides it for every way to `published`: create, seller update, moderation approval and
restore. It runs in the write transaction after the seller lock; today only create and hold take that lock (`store/txwriter.go:39-47`), so a draft
could be published while the shop is being closed.

- Publishing in a shop that is not active is refused with `SHOP_NOT_SELLING`; a draft stays a draft. Approval in such a shop stores `held`.
- A held listing keeps one prior status and returns only when both reasons are gone. When one of two reasons ends, it stays held and the stored
  reason is rewritten.
- New reason `SHOP_NOT_ACTIVE`, set only by the server, with its own text in the seller app. Today every hold says that the account is restricted.
- A listing held only because the shop is closed can still be edited, with the usual screening, and deleted by its owner.
- Staff who moderate may reject or ban a held listing. Otherwise closing the shop would protect a scam listing from moderation.
- The ads of a shop that is not active take no slot: `promotion` reads `shop.events`.

## 5. Steps

The order against the staff steps is in plan.md, section 4. Within S the order is fixed: the version before must run on
the newer schema, because a rollback keeps the migration.

| Step | Content | Size | Done when |
|---|---|---|---|
| **S0** | ADR-0026 amends ADR-0020 (`identity` keeps staff rights, ADR-0027, is the counter-example): data or an operating area with its own responsible person and its own rate of change may be split; the ADR names every transaction that is cut and what replaces it. Fixed counts and service lists in tests and forms come from `units.yaml`, because four services follow. The skill `new-go-service` gets the steps it lacks | S | `repo_doctor.py` and the tooling tests pass; a made-up unit makes each list test react |
| **S1** | First a small PR with the parts in `identity`, `audit` and the gateway (scopes, status rule, audit actions), before P2 starts. Then the service `shop`: contract, database, events, scopes, the catalogue entries `shop.view` and `shop.suspend`, gateway route and gate, chart, dev and staging settings, and all topics with their dead letters, also those that S2 needs. Public bucket `shop-images`, keys `<shop_id>/...`; an erasure deletes the images first, then the row, and once more after signed upload links have expired. Nothing reads the service yet | L | Two parallel `CreateShop` give one shop; suspend, close, reopen: still suspended; create after erasure is refused; the banner answers 404 after the erasure, also when the database was down for more than 25 s; a visitor can read a shop and sees no ward; a restricted seller loses `listing.write` and `shop.write`; a second release without contract change is rolled back alone |
| **S2a** | Only adds, refuses nothing. `listing` 0002: `shops_copy`, nullable `shop_id`, `featured_listings`, `account_held` (true for rows held today for `seller_enforcement`). Copy and consumer. A subcommand of `listing` opens a shop for each present seller with name, slug, tagline, theme and featured products of the storefront, sending place Hà Nội, because all data is test data; banners are not carried over. Onboarding asks for name, province and ward. Screens and `notification` read `shop`. The page `/shop/...` takes a shop id, an owner id or a slug and leads the last two to the shop id, so old share links work. Seed and e2e helpers open a shop | L | The command leaves 0 listings and bundles without a shop in dev and staging, and a second run changes nothing; one shop name on the product page, in chat and in the notice; an old share link opens the shop; a listing that was held stays held |
| **S2b** | The rules: no listing without a shop, 4.4, close, reopen, suspend, the form for a seller without a shop, ads of closed shops. Admin app: area "Cửa hàng" with one page, search and suspend, in `areas.ts` | M | Close the shop: products leave the search and the owner can still buy; ban, close, lift the ban: products stay held; publish and close in parallel: nothing stays on sale; ban a listing in a closed shop, reopen: it stays banned; a member of a group with `shop.suspend` can suspend, the voucher team cannot; a checkout passes with `shop` stopped |
| **S3a** | The storefront RPCs, `ImportShop` and every use of the table `storefronts` go, also in the erasure. `shop_id NOT NULL` after the command was run again and reports 0 | S | No `UpsertStorefront`, `GetStorefront`, `BatchGetStorefronts` in contracts, services and apps; no SQL on `storefronts` outside the migrations |
| **S3b** | A later release drops the table `storefronts` | XS | The number of listings is unchanged; the image of S3a passes its tests on the schema without `storefronts`. `deploy.py` refuses a rollback of a release that is only SQL, so a rollback is no check here |
| **S4** | `shop_id` on cart line, order and the search document, with a filter. `order` gets it from the listing it already reads. A repeatable command sends `ListingChanged` for every listing. Orders placed before keep an empty value | M | Two sellers in one cart give two orders with the right shop; no published search document lacks a shop in dev and staging; the access tests pass unchanged |
| **S5** | Shipping fee from the sending place to the buyer. `listing` returns the province from its copy; `order` keeps `ship_from` and the promised day on the order; region per province in `admin-units` | M | A table over 34 x 34 provinces; preview equals order with two shops in different provinces; the amounts in the present scenarios stay valid with e2e shops in Hà Nội |

**Releases** (the staff side and the common rule are in plan.md, section 4)

- **Gate before S3a merges:** S2a and S2b are healthy in dev and staging, and the command reported 0 in both. S3a makes the column `NOT NULL` and removes the RPC the command needs.
- **Gate before S3b merges:** S3a is healthy in both.
- S1: `platform` (database, roles, topics), then `audit` and `identity`, then `shop`, then `edge`. `deploy.py` refuses `shop` before `platform`.
- S2 to S5 change contracts that other contexts read, and staging checks that the contracts fit. So one call names all of them: `catalog edge ordering
  growth messaging ai buyer seller admin`, with `shop` first when it changed. A rollback names the same list.
- The command of S2a runs after the release in dev, after the promotion to staging, and again after any rollback.
- The merged 0001 file of `listing` is never edited: the running databases would keep the old schema behind a green Job.
- `buf breaking` can be opened only for a whole file: `listing.proto` gets the exception in S3a and loses it in the next PR.
- A present local stack runs the database script once more inside the Postgres container; `down -v` is not needed.

## 8. Risks and what is unproven

- **E2e helpers are probably the largest part of S2a.** 57 files of `e2e` and `tools/seed` mention a seller role or create a listing (upper bound); there are
  several register helpers, and they should become one.
- **Empty copies.** A fresh environment has no `shops_copy`. New listings are covered by `GetShop`; holds need the resend command.
- **No database checks that `shop_id` and `seller_id` of a listing agree.** `shop` is the only source and the value never changes after creation.
- **Erasure is no longer one transaction.** For some seconds a shop page can be empty.
- **A nearly full e2e run at each promotion of S2a to S5**, because almost every context moves. The gate allows 20 minutes.
- **Memory:** two more small Go pods, not measured.
- **Not checked:** the live cluster, and whether each `<service>_db` is clean at its present version. S1 begins with that check.
- F1 to F3 and M1 to M3 were found by reading. The red tests decide whether they are real.
