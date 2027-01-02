# seller

Next.js 15 (App Router, SSR, `output: "standalone"`) seller app of the marketplace: the seller centre that used to live under `/seller` in `apps/buyer`. It is a UI shell like the buyer app: it owns no business capability, no database and no broker topics, and talks only to `gateway`. Decision: `docs/frontend/adr/FE-0006-three-apps-on-the-platform.md` (three apps on the platform, ports 3000/3001/3002, per-app sessions).

Status: compose service `seller`, port `:3001`. Stack: React 19, Tailwind 3, Connect-ES (`@connectrpc/connect-node`), `@fe-platform/*` workspace packages, Biome, Vitest.

## 1. Contract

**Serves** (HTTP only):

| Route | What | Gate |
|---|---|---|
| `/` | Redirects to `/seller` | none |
| `/login` | Seller login form (there is no register page here: "Đăng ký ngay" opens `/register` of the buyer app, "Quên mật khẩu?" its `/forgot-password`). Takes `?next=<path>` (the buyer app's "Kênh Người Bán" link sends `next=/seller`) or the older `?returnUrl=`, both checked by `safeReturnUrl`; a user who already has a seller session with `listing.write` is sent straight to it (default `/seller`) | none |
| `/sell` | Redirects to `/seller/new` | none |
| `GET`/`HEAD`/`POST /auth/handoff` | SSO hand-off landing (`src/app/auth/handoff/route.ts`, `createHandoffHandler` from `@fe-platform/session`): `GET ?code=&next=` peeks the code (`PeekHandoffCode`, target `SELLER`) and renders a confirmation form; `POST` (same-origin only) redeems it (`RedeemHandoffCode`), sets `seller_session`/`seller_refresh` and redirects to `next`. A failure redirects to `/login?next=` (a cross-origin `POST` to plain `/login`). The middleware adds `no-store`, a `default-src 'none'` CSP and `X-Frame-Options: DENY`; the access log writes `code=REDACTED` (`src/lib/access-log.ts`) | Public; the code is the credential |
| `/seller/*` | A side menu with named groups (`WorkNav`, folded state in the `work_nav_folded` cookie, folded below 1024px without it, a drawer below 768px) and one `PageHeader` per page. Every list table stacks below 768px with its action last; a cursor list offers "Trang đầu", "Trang trước" and "Trang sau" and keeps the way back in `?back=`; a status is a `StatusTag`; the order tabs include "Đã hủy"; `/seller` with `q`, `status`, `page` or `cursor` redirects to `products`. Workplace (a Suspense-wrapped "Bắt đầu bán hàng" getting-started card above the KPI row, built from `GetShop`, `ListMyListings`, `ListMyShopVouchers` and `ListMyCampaigns` at page size 1 for the session's own seller id, 3 s per source, "chưa rõ" for an unavailable one, hidden once all four steps are done), `products` (the product list, which has a quick edit ("Sửa nhanh") of price and stock that saves the page with one `BatchUpdateOffers`, and pages on the server through `ListMyListings` with `?status=&q=&cursor=` at 20 rows), on the Workplace the KPIs "Tổng sản phẩm"/"Đang bán" come from the page `total` of an unfiltered and a published-only `ListMyListings` call and recent orders from one `ListSellerOrders` call of 5 rows, `new`, `notifications` ("Thông báo": the notices of the audience SELLER (orders, returns and refunds, the wallet and chat; a wallet notice opens `/seller/wallet`) from `ListNotifications`, 20 per page by `?page=`, in the words of `packages/web/contract`; a row marks itself as read and opens its link, a `/chat` link on the buyer app, and "Đánh dấu tất cả đã đọc" marks this audience only; the menu shows the unread count from `GetUnreadCount`, "99+" above 99 and none when the read fails), `[id]/reviews` (the visible reviews of an own listing from `ListReviews`, 10 per page, each with its reply or a form for the one final reply through `ReplyToReview`), `new` and `[id]/edit` (the listing form has optional brand, origin and weight, money fields with separators and character counters, focuses the first wrong field after a refused save and asks before a link or a closed tab drops unsaved work), `[id]/edit` (only for the owner of the listing; anyone else, also an admin, sees "Không có quyền chỉnh sửa"; a price over 1,000,000,000,000 or a stock over 2,147,483,647, of the listing or of a variant, is refused at its field, as `listing` does; a variant has one select for colour and one for size with the values of the category, and "Khác" asks for a text that the filters do not use), `orders`, `orders/print`, `orders/[id]` (the last two only for the seller of the order; `orders/[id]` has the card "Đối soát thanh toán" with the statement of the order from one `GetOrderStatement` call of 2 s: the cash of a cash order, one row for each total, the net through the wallet, the part paid with xu, whether the money is still held and the lines; an order without a statement says so, and a failed read shows no amount and "Thử lại"; the tab "Trả hàng / Hoàn tiền" of `orders/[id]` lists every return, refund and cancel from one `ListOrderUndos` with the card `UndoCard` and a button for each allowed action: a card names the returned lines and the shipping fee, a rejection asks for one of five reasons, the confirmation of a refund shows the amounts of `QuoteUndo` with the fee, "Nhập lại kho" asks per line how many units can be sold again and calls `RecordGoodsBack` once, and a failed read offers only "Thử lại"; a failed action keeps its dialog with the error inside, and the error of an approval stands in its card; a disputed return reads "Đang khiếu nại" with the amount, keeps the buttons that the answer allows, says that the money of the order is held only when the answer has `order_money_held`, and the app reads no dispute and no complaint), `analytics` (funnel, revenue and a 14-day demand forecast card for the top five listings of the selected range; a failed forecast shows "Dự báo tạm thời không khả dụng", never zeros; a card "Tồn kho" from two calls of `GetStockReport`, with the names from `BatchGetListings`: the units that need care first, with stock, time out of stock, sales, days of cover and revenue class, and the goods that nobody bought for 30 days; a table whose call failed shows its error, never zeros), `ads` (create form plus a campaign table paged at 20 with pause and resume; a list failure shows an error with a retry link and keeps the form), `marketing`, `bundles`, `plans` (price per term, period end and renewal state from `getMySubscription`; a read failure shows an error and disables every plan button; after a subscription the toast compares the returned plan id with the requested one and warns when another plan is active or the paid plan has lapsed), `shop`, `wallet` (shows "Có thể rút" and "Đang giữ" from `GetWalletBalance` with the sentence that order money is held until the order is completed, its returns are over and no dispute is open, and above it, while `held_for_rulings` is above 0, the part of the held amount that waits for a cash that staff ruled; the payout form checks against the first, and a payout refused with `FUNDS_ON_HOLD` points to "Đang giữ"; a plan fee is taken from the whole balance; a balance below 0 has the card of the debt with its day, cause and order, and a failed read of the balance shows neither amounts nor that card; "Rút tiền" asks for the bank, the account number and the account name and calls `RequestPayout` with one key per submission, and after an attempt without an answer keeps the fields and the key locked until the submission succeeds; while an attempt has no answer the fields stay locked and only the same submission can be sent again; the payout history from `ListPayoutHistory`, paged by `?payouts=` at 10 rows, shows the status, the reason of a rejected or failed payout and, once transferred, the day and the transfer code, and a failed read of it leaves the money and the ledger in place; the ledger from `ListLedgerEntries` has 20 lines to a page by the cursor of the server, `?cursor=&page=`, each line of an order links to it, and a failed read offers "Thử lại" to the first page), `verification` (KYC upload) | `src/app/seller/layout.tsx`: `/login?returnUrl=` when anonymous; without `listing.write` it renders `SellerAccessDenied` in place ("Tài khoản Người Bán đang bị hạn chế") when the token's `status` is `restricted`, otherwise the `SellerOnboarding` terms screen ("Đồng ý và trở thành Người Bán" calls `AuthService.BecomeSeller` with the terms version, stores the returned access token and opens `/seller/new`; `src/features/seller/onboarding.ts`; the screen links to the buyer `/dieu-khoan-nguoi-ban` page through `buyerAppUrl()`, and after `BecomeSeller` succeeds the action calls `PrivacyService.RecordConsent` with purpose `SELLER_TERMS` and the terms version, best-effort: a consent write failure does not undo seller status, and a denied `BecomeSeller` writes no consent row), each with a plain link to the buyer home page and a "Đăng xuất" button; with access, the layout shows "Về trang mua sắm" (`BuyerStorefrontLink`: a hand-off to the buyer `/auth/handoff`, falling back to the buyer `/login?next=/`); the gateway re-enforces scopes on the data. `/seller/orders` selects up to 50 to-ship orders for bulk shipping (`BulkShipModal`, `bulkShipOrdersAction` in `src/features/order/actions.ts`: one `UpdateOrderStatus` SHIPPED per distinct order with no tracking number, because `order` makes the code, 4 at a time within 15 s, failed rows stay selected; "Giao cho Chuồn Chuồn" on a row or an order page does the same for one order after a confirmation, and is offered only for a paid order or a cash order that waits; in print only the packing slip is shown) and `/seller/orders/print?ids=` renders packing slips for up to 50 of the seller's own orders, listing the ids it could not print (`src/app/seller/orders/print/page.tsx`). The slip and `/seller/orders/[id]` share `OrderDetailView`, whose tab "Vận chuyển" reads `LogisticsService.GetTracking` (only when open and the order has a tracking number), which shows "Gửi từ" and "Dự kiến giao" beside the delivery address when the order has them (no promised day once cancelled), and tags the lines of a bundle "Combo", shows their share of the bundle discount and takes it off the line total. `/seller/orders` pages on the server: one `ListSellerOrders` call (`listSellerOrdersPage`, `src/lib/gateway/orders.ts`) per view with `?status=&q=&cursor=&page=` at 20 rows, tab badges from the response `status_counts`, `q` cut to 100 characters, and an unknown cursor or a failed call shows a retry state. `/seller/ads` and `/seller/bundles` pick listings through `ListingPicker` (`src/features/seller/ListingPicker.tsx`), which searches the seller's published listings via `searchMyListingsAction` (20 options, `listing.write` required). `/seller/marketing` is the marketing hub (tabs `?tab=voucher|flashsale`, cursor paging `?cursor=`, flash-sale `?status=`): the seller's own shop vouchers and flash-sale campaigns with create, deactivate and cancel, times typed and shown in Vietnam time, all behind `listing.write`; the seller id never travels in a request. `/seller/shop` reads the shop of the session owner (`GetShop` by owner id), shows its status (an active shop can be closed after a confirmation through `CloseShop`, a closed one reopened through `ReopenShop`, a suspended one shows the reason of staff and no button) and offers a form that opens one (name, province, ward; `CreateShop`) to a seller without it; otherwise it edits name, place, banner (10 MB JPEG/PNG/WebP, uploaded through `GetShopImageUploadUrl`), tagline (120 characters) and theme through `UpdateShop`, with only the changed fields and the version that was read, and up to 6 featured listings through `SetFeaturedListings` (pre-filled from `ListFeaturedListings`, titles by `BatchGetListings`); a failed save names the part that was not saved. The menu shop card and the public link take name and shop id from `shop`. `/seller/new` and `/seller/bundles` show the form that opens a shop to a seller without one; the refusals `SHOP_REQUIRED` and `SHOP_NOT_SELLING` of `listing` have their own texts, the second with "Lưu bản nháp". A listing held with `SHOP_NOT_ACTIVE` says that the shop is not active and stays editable, also in the quick edit; one held for the account stays locked |

There is no `/admin` route and no link to the admin app.

Every page is `noindex, nofollow` and titled `<page> | Agora` (`src/app/layout.tsx` metadata `robots` and title template).

Dates and times are always shown in `Asia/Ho_Chi_Minh` through `src/domain/dateTime.ts`; `src/domain/dateTimeUsage.test.ts` fails when another file formats a date, and `date-time-usage.test.ts` does the same for the shared mappers in `@fe-platform/contract`. A `datetime-local` value is read as Vietnam time in any browser zone by `parseVnDateTimeLocal` of the same helper. A server action that throws inside `useAsyncAction` is logged in the browser console and shown as one generic error toast (`AsyncActionProvider` in `@fe-platform/ui/adapters/ToastProvider`). Every page sends `frame-ancestors 'none'`.

Errors of server actions: the words of a refusal come from `refusalText` and `errorText` (`@fe-platform/contract/views/refusals`) by its `ErrorInfo` domain and reason; where an action has no words it keeps its own text by status or shows `GENERIC_ERROR_MESSAGE`, never the backend message.

**Consumes**: only `gateway` (`GATEWAY_URL`) through `src/lib/gateway/*` (`server-only`), on top of `@fe-platform/gateway-server` and `@fe-platform/contract`. Links to buyer pages (public listing, public shop, chat, home) go to the buyer app through `buyerAppUrl()` in `src/lib/apps.ts`.

**Session** (`@fe-platform/session`, preset `seller`, `src/lib/session-config.ts`): cookies `seller_session` (access, 1 hour) and `seller_refresh` (refresh, 30 days), `httpOnly`, `sameSite=lax`, `path=/`, no `Domain`. On HTTPS (`X-Forwarded-Proto: https` or `COOKIE_SECURE=true`) both names carry the `__Host-` prefix and the `Secure` attribute. `src/middleware.ts` is `createSessionMiddleware` from the package: it refreshes an unusable access cookie once through the gateway, clears both cookies on `Unauthenticated`/`PermissionDenied`, and renders anonymous on a transient failure. The buyer app keeps `session`/`agora_refresh`, so the two apps never overwrite each other's cookies on the same host.

## 2. Events

None. Seller routes carry no tracking components (`src/app/seller/tracking.test.ts`). `trackAiInteraction` in the listing studio pushes to `window.dataLayer` only; no GTM container loads in this app.

## 3. Data

No database, no migrations.

## 4. Configuration

| Var | Read at | Default | Used in |
|---|---|---|---|
| `GATEWAY_URL` | runtime | `http://127.0.0.1:8080` | `@fe-platform/gateway-server` |
| `NEXT_PUBLIC_GATEWAY_URL` | build | `http://localhost:8080` | `next.config.mjs` (CSP) |
| `NEXT_PUBLIC_BUYER_APP_URL` | build | `http://localhost:3000`; every link to the buyer app goes through `buyerAppUrl()` | `src/lib/apps.ts` |
| `NEXT_PUBLIC_MEDIA_BASE_URL` | build | `http://localhost:9000/listing-images` | `src/domain/media.ts` |
| `TRUSTED_PROXY_HOPS` | runtime | `1` | `@fe-platform/gateway-server` |
| `COOKIE_SECURE` | runtime | unset (`true` forces `Secure` and the `__Host-` prefix; TLS environments only) | `@fe-platform/session` via `src/lib/gateway/session-cookie.ts` |
| `NEXT_PUBLIC_SELLER_APP_URL` | runtime | `http://localhost:3001`; this app's own origin, checked against the `Origin` of a hand-off `POST` | `src/features/handoff/config.ts` |

`build` settings are build args of the `Dockerfile` and are fixed in the image: a value in the container environment has no effect. `packages/web/scripts/app-settings.test.mjs` compares this table, the `Dockerfile` and compose.

The onboarding screen asks for the shop name ("Tên shop", filled with "Shop " and the display name of the account) and the province and ward the shop sends from (the ward is not shown to buyers). `acceptSellerTerms` checks them before `BecomeSeller` and opens the shop with the new token (`CreateShop`); when only that fails, the seller still enters and lands on `/seller/shop?open=failed`.

The terms version sent to `BecomeSeller` is the constant in `src/features/seller/domain/onboardingTerms.ts`; a test compares it with the first `SELLER_TERMS_VERSIONS` entry of `identity` and with the legal page of the buyer app.

## 5. Run locally

```bash
docker compose up --build seller gateway   # plus the services you need
```

Standalone dev (needs a gateway on `GATEWAY_URL`):

```bash
npm ci               # once, from the repository root (one npm workspace)
cd apps/seller
npm run proto        # generates the client in packages/web/contract (gitignored)
npm run dev          # http://localhost:3001
```

## 6. Build, test and lint

| Command | Does |
|---|---|
| `npm run proto` | Generates the client of all frontends from `contracts` into `packages/web/contract/src/generated/` |
| `npm run dev` / `build` / `start` | Next dev server on 3001 / production build / serve on 3001 |
| `npm test` | `vitest run` |
| `npm run check` | PR gate: `biome check .` + `tsc --noEmit` + `fe-checks tokens` + `fe-checks boundaries` + `vitest run` |

The tests need Node >= 22.12 (vitest 5, jsdom 26, the versions `packages/web` uses).

Checks: `npm run check`, which the CI runs; `npm run build` runs with the image after the merge.

## 7. Spec and verification

- OpenSpec change `openspec/changes/archive/2026-11-02-team-frontend-seller-app`.
- E2E: `e2e` drives this app at `SELLER_BASE_URL` (default `http://localhost:3001`); seller page objects set `app = "seller"` and `e2e/tests/e2e/support/apps.py` routes `/seller*` and `/sell` here.
- Feature manifest: `FEATURES.yaml` in this directory (546 entries, `grep -c '^  - id:' FEATURES.yaml`: those moved from `apps/buyer/FEATURES.yaml`, every entry routed under `/seller` or `/sell` or verified by a test in this app, plus the SSO hand-off and seller onboarding entries). Gate: `make -C e2e features-check`.

## 8. Shared platform packages

`@fe-platform/tokens`, `ui`, `contract`, `gateway-server`, `session`, `analytics`, `checks` and `config` are packages of the npm workspace at the repository root (`docs/frontend/adr/FE-0009-one-npm-workspace.md`): a change in `packages/web/` is used here at once, with nothing to pack or copy. There is one `package-lock.json`, at the root. `Dockerfile.dockerignore` is the allow-list of the image build.

## 9. Known gaps

- Duplicated from `apps/buyer` on purpose (to be shared or trimmed later): the read functions of `src/lib/gateway/{listings,orders,payment,shops}.ts` (the mappers are shared), `src/features/auth/{LoginForm,actions}` (their helpers are shared: `@fe-platform/session`), `src/features/order/OrderStatusBadge.tsx`, and `src/features/account/skeletons.tsx`.
- SSO with the buyer app is a one-time hand-off code (buyer "Kênh Người Bán" and the seller layout's "Về trang mua sắm"); other links to the buyer app, such as "Chăm sóc khách hàng", still open it with whatever buyer session it has. Logout ("Đăng xuất" in the sidebar, the mobile drawer and the in-place 403) revokes the server session and clears only `seller_session`/`seller_refresh`.
- `NEXT_PUBLIC_SELLER_APP_URL` is read at runtime and defaults to `http://localhost:3001`: any other host must set `NEXT_PUBLIC_SELLER_APP_URL` in the container environment, or every hand-off `POST` is refused (`tools/devenv/agora_env.py` sets it for feature environments).
- Locally the gateway trusts this app: compose sets `TRUSTED_PROXIES=buyer,seller,admin` (service `gateway` in `infra/compose/services.yaml`). The gitops gateway config still trusts only `buyer` (`TRUSTED_PROXIES` in `infra/gitops/services/gateway.yaml`), so in a deployed environment the gateway ignores the `X-Forwarded-For` this app sends on login and refresh and records the pod IP instead of the browser IP.
- Nothing deploys this app: `infra/gitops/services/seller.yaml` exists, but no environment has settings for it (`infra/gitops/envs/<env>/services/`), and none sets `COOKIE_SECURE` for it (`infra/gitops/README.md` known gaps).
