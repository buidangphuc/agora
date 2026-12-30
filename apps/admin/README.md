# admin

Next.js 15 (App Router, SSR, `output: "standalone"`) admin app of the marketplace, on its own host (FE-0006, `docs/frontend/adr/FE-0006-three-apps-on-the-platform.md`). It renders the operator screens and holds the admin session cookie. It owns no business capability, no database and no topics; the gateway enforces every scope on the data.

Status: compose service `admin`, port `:3002`. Stack: React 19, Tailwind 3, Connect-ES (`@connectrpc/connect-node`), `@fe-platform/{tokens,ui,contract,gateway-server,session}` workspace packages, Biome, Vitest.

## 1. Contract

**Serves** (HTTP only):

| Surface | What | Authorization |
|---|---|---|
| `/` | Redirects to the first page of the person (`startPageFor` in `src/domain/areas.ts`) | none |
| `/login` | Admin sign-in (no registration link, no sign-up route). Takes `?next=<path>` or `?returnUrl=`, both checked by `safeReturnUrl`; a session that already has scope `admin` goes straight there (default `/admin/cockpit`) | public |
| `/admin/cockpit`, `/admin/cases`, `/admin/audit`, `/admin/vouchers`, `/admin/vouchers/new`, `/admin/vouchers/[code]` | Ops cockpit (with four insight panels: placements, retention, experiments, AI surfaces; query params `window`, `weeks`, `range`, `flag`; a report the gateway refuses shows the 403 result, an expired session goes to login; the links to listing moderation and reports are drawn only with `moderation.view` and `report.view`), held referral rewards (`/admin/cases`, `?status=HELD|PENDING|RELEASED|VOID`: signals in words, links to both users, "Trả thưởng" and "Hủy thưởng" with a required note through `ReferralService.ResolveHeldReward`, audited by `referral`), audit log, platform vouchers (list with a per-row "Ngừng voucher", create, detail with stop and edit of `ends_at`/`quota`) | `src/app/admin/layout.tsx`: `/login?returnUrl=` without a session; the middleware asks for the scope of the page (`src/domain/areas.ts`); each page and action asks `requirePermission` (`src/lib/gateway/permission.ts`): `voucher.view` or `voucher.edit` on the voucher pages, `admin` on the others (the order, document and user pages below ask for their own permissions); the services re-enforce |
| `/admin/disputes` | "Khiếu nại": disputes of one status (`ListDisputes`, `?status=open|investigating|resolved|rejected`, `?cursor=`, `?dispute=` opens one, whose claimant and defendant link to their customer page) with the rulings of the state machine (`ResolveDispute`). `/admin/cases?tab=disputes`, or `/admin/cases?dispute=` without a tab, redirects here | `dispute.view`; the ruling controls need `dispute.decide` |
| `/admin/customers/[userId]` | "Khách hàng", not in the menu, linked from the user list, the buyer of an order and a dispute: account (`ListUsers` by id), newest orders as buyer (`ListOrdersForStaff`) and disputes of every status (`ListDisputes` with `user_id`). A part without its permission is not drawn and its call is not made | any of `user.view`, `order.view`, `dispute.view`, one per part |
| `/admin/listings` | "Kiểm duyệt tin đăng": the queue of flagged listings (`ListModerationQueue`, 20 rows, `?cursor=`) with approve, reject and ban (`ModerateListing`). `/admin/cases?tab=queue` redirects here with its cursor | `moderation.view`; decisions need `moderation.decide`, also in the row of a report |
| `/admin/reports` | "Báo cáo vi phạm": reports of one status (`ListReports`, `?status=OPEN|ACTIONED|DISMISSED`, `?cursor=`) with "Xử lý tin đăng", "Đóng báo cáo" (`ResolveReport`) and "Xem đánh giá". `/admin/cases?tab=reports` redirects here with its status and cursor | `report.view`; closing needs `report.decide`, the listing decision `moderation.decide`, the link to the reviews `review.view` |
| `/admin/orders`, `/admin/orders/[orderId]` | "Đơn hàng": search by order, buyer, seller, status and day of creation (`OrderService.ListOrdersForStaff`, days in `Asia/Ho_Chi_Minh`, `?cursor=`). One order (`GetOrder` first; opening it is audited by `order`, and a refusal stops every other call) with amounts, address, sending province and promised day (no promised day once cancelled), shipment and steps, and its returns only with `return.view`. Ship, mark completed and force cancel by state | `order.view`; `order.edit` for shipment and completion, `order.force_cancel` for the cancel |
| `/admin/returns` | "Trả hàng": the queue of returns (`ListReturnsForStaff`, oldest first, status tabs, default waiting) with approve, reject and the ending that fits the payment, each confirmed | `return.view`; decisions need `return.decide` |
| `/admin/cod-flags` | "Cờ COD": sellers flagged for returns settled outside (`ListSellerCodFlags`, `ResolveSellerCodFlag`). `/admin/cases?tab=cod` redirects here | `cod_flag.view`; decisions need `cod_flag.decide` |
| `/admin/shops` | "Cửa hàng": shops with name, slug, owner, province, status and the reason of a suspension (`ShopService.ListShopsForStaff`, newest first, `?q=`, `?owner=`, `?status=active\|closed\|suspended`, `?cursor=`). "Tạm dừng" (reason of 1 to 500 characters) and "Bỏ tạm dừng" call `SetShopSuspension`; `shop` audits it first, and a failed audit changes nothing | `shop.view`; suspending needs `shop.suspend` |
| `/admin/kyc` | "Xác minh người bán": seller documents of one status, oldest first (`?status=`, `?cursor=`). "Xem tài liệu N" reveals a 5-minute link and writes the access audit entry; approve or reject with a reason code; a document that changed after the submission leaves only the rejection. `/admin/cases?tab=kyc` redirects here with its status and cursor (`src/middleware.ts`) | `kyc.view`; the file buttons need `kyc.open_document`, the decisions `kyc.decide` |
| `/admin/users` | "Người dùng": accounts by login, name or id, with the status form (`AccountAdminService.ListUsers`, `SetUserStatus`). Staff and owner rows link to `/admin/staff/[userId]` and have no form. The links to a user on the cockpit, payouts, referral rewards and COD flags are drawn only with `user.view` | `user.view`; the status form needs `user.set_status` |
| `/admin/reviews` | Visible reviews of one listing (`EngagementService.ListReviews`, `?listing=<id>`, `?rating=1..5`, newest first, 20 rows, `?page=` from 1; a page past the end shows the last one). Without a listing id it asks for one and calls nothing. "Ẩn" opens a dialog with a required reason of at most 500 characters and calls `HideReview`; an error keeps the dialog open. `?view=hidden` ("Đã ẩn") lists the hidden reviews (`ListHiddenReviews`) with the time and the reason of the hide and without the star filter; "Hiện lại" asks for a reason too and calls `UnhideReview`. A report row in `/admin/reports` links here ("Xem đánh giá"). The reviewer id and the order id are left out of the page, photos are links (`http` and `https` only), the reason is never logged | `review.view`; "Ẩn" and "Hiện lại" need `review.hide`; the gateway and the engagement service require `review.hide` for `HideReview` and `UnhideReview` and `review.view` for `ListHiddenReviews`, and engagement audits the first two before the change (fail-closed). `ListReviews` is public |
| `/admin/payouts` | Payouts of one status (`PaymentService.ListPayouts`, `?status=pending|completed|rejected`, oldest first, 20 rows, paged by `?cursor=`) with the name of the bank and a masked account number (the page masks a pending one, every other status shows the text of the server) and the seller balance. A pending row offers "Hoàn tất" (a dialog with the full account number; disabled when `can_complete` is false) and "Từ chối" (a required reason of at most 200 characters, which the seller reads), both through `ResolvePayout`. A row of a banned seller (`seller_banned`) has the badge "Người bán bị khoá", and its dialog says so and offers "Giải ngân cho người bị khoá", the only button that sends `release_banned`; a `SELLER_BANNED` answer for another row says that the seller was just banned and reloads the list. A payout resolved elsewhere, with the other outcome or with the same one (`already_resolved`), closes the dialog, says "đã được xử lý" and reloads the list; an unavailable audit log keeps the dialog open. Bank details never enter a URL or a log | `payout.view`; decisions need `payout.decide`, the seller id links to the wallet with `wallet.view`; payment audits the resolve (fail-closed) |
| `/admin/payouts/refunds` | "Hoàn tiền": money on its way back through the provider (`PaymentService.ListProviderRefunds`, `?filter=failed|unmatched|all`, oldest first, 20 rows, `?cursor=`). A failed row offers "Gửi lại" and "Đã trả thủ công" (a required note), both through `ResolveProviderRefund`; payment asks the provider before it records a payment by hand | `refund.view`; decisions need `refund.decide`; payment audits the decision (fail-closed) |
| `/admin/payments` | "Tra cứu thanh toán": one payment by order or payment id (`PaymentService.GetPayment`, `?order=`, `?payment=`) with its refunds, and with `wallet.view` the settlement of the order. "Hoàn tiền" (`RefundPayment`) takes whole đồng up to the remainder and a reason, confirms the amount, and keeps one refund id until it succeeded or the form is opened again | `payment.view`; the refund needs `payment.refund` and is audited by payment (fail-closed) |
| `/admin/wallets` | "Ví người bán": balance and ledger of one seller (`GetWalletBalance`, `ListLedgerEntries`, `?seller=`, 20 rows, `?cursor=`) | `wallet.view` |
| `/admin/xu` | "Xu của người mua": the open xu (`XuService.GetXuLiability`) | `xu.view` |
| `/admin/campaigns` | Every flash-sale campaign (`FlashSaleService.ListCampaigns`, `?status=scheduled|active|ended|cancelled`, paged by `?cursor=`), with cancel (scheduled or active) and edit (scheduled) per row (`CancelCampaign`, `UpdateCampaign`) and a notice when the kill-switch is off (`flash_sale_disabled`) | `campaign.view`; cancel and edit are drawn and run only with `campaign.edit`, and the promotion service audits them (fail-closed) |
| `/admin/campaigns/new` | Create a flash sale (`FlashSaleService.CreateCampaign` with an `idempotency_key` generated per form, so a retry after a timeout cannot create a second campaign): form, review dialog with a summary, then the campaign the server returned | `campaign.edit`; the promotion service requires `campaign.edit` or `listing.write` and audits a staff create (fail-closed) "Giới hạn mỗi người mua" is optional here and in the edit form; empty means no limit. |
| `/admin/staff` | "Nhân viên": staff accounts with groups, status and last sign-in (`StaffService.ListStaff`, paged by `?cursor=`); "Thêm nhân viên" (`CreateStaff`) shows the one-time password once; "Đổi nhóm" sets the groups of a member (`SetStaffGroups`) and says when the person must sign in again | scope `staff.manage` (owner); identity re-enforces and audits each change |
| `/admin/staff/groups` | "Nhóm quyền": groups with permissions and member count, and creation from checkboxes by area (`ListStaffGroups`, `CreateStaffGroup`); an edit permission ticks its view, a sensitive one asks for a confirmation | scope `staff.manage` |
| `/admin/staff/[userId]` | One person (`GetStaff`): groups, state and last sign-in, a link to the audit log with this person as the target, and only the actions that the server accepts: groups, new one-time password (`ResetStaffPassword`), end or restore employment (`EndStaff`, `RestoreStaff`), make or unmake an owner (`SetOwner`), each confirmed first | scope `staff.manage`; identity re-enforces and audits each change |
| `/admin/staff/groups/[groupId]` | One group: change name, description and permissions (`UpdateStaffGroup`) or archive it (`ArchiveStaffGroup`); before a change that ends sessions the page says how many people must sign in again | scope `staff.manage` |
| `/admin/plans` | Seller subscription plans, read only (`SubscriptionService.ListPlans`) | scope `admin`; the promotion service serves the catalogue to any caller |
| `/label` | Blind labelling screen for an `eval.label` session (`EvalService.NextTask`, `SubmitLabel`): question, answer, listing cards and context as plain text, never the task id; verdict, critique required on a fail, 2000/8000 code-point limits, one submit per click, "Hết việc cần gán nhãn" when the queue is empty | scope `eval.label` or `admin`; otherwise "Không có quyền" |
| `/admin/eval/labelers` | Create a labeler account (`CreateLabeler`; a phone number or an email address); the one-time password is shown once in the action result with a copy button and never stored in the browser | scope `admin` |
| `/admin/eval/batches` | Create an evaluation batch (`EvalAdminService.CreateBatch`): size 1..500, criterion (relevance, groundedness, safety_scope, language_tone), audience (synthetic, real, both; labeler batches are served synthetic-only), a non-empty subset of features (price, stock, returns, cod, general) and gold, repeat and double ratios 0..0.5, validated before calling; shows the returned batch id, a field-level `InvalidArgument` on that field and any other failure as "Không tạo được lô", keeping the entered values | scope `admin` |
| `/change-password` | Forced password change when `AuthResult.must_change_password` is set; `/admin/*` and `/label` redirect here until `ChangePassword` succeeds | the restricted session itself |
| `/forbidden` | The "Không có quyền" page with a logout button | none |
| `GET /api/admin/metrics` | Cockpit refresh, proxies `fetchCockpit` | 401 without a session, 403 without scope `admin`; the gateway enforces the scope too |

Areas: `src/domain/areas.ts` lists every page below `/admin` and `/label` with its area, label, scope and whether it is in the menu. The menu, the start page and `src/middleware.ts` come from it. A path that is not listed or not allowed goes to `/forbidden` (403 for `/api/**`); a session whose scopes open no page goes to `/no-permission` ("Tài khoản chưa được giao quyền"). `/`, `/admin`, sign-in and the forced password change lead to the first page of the menu.

With `eval.admin`, moderation (`/admin/listings`) also lists assistant replies from `EvalService.ListReviewItems` (page size 20, current page only) as the item type "Trả lời trợ lý"; "Duyệt" resolves with `VERDICT_PASS`, "Từ chối" with `VERDICT_FAIL` and a required "Lý do" of at most 2000 code points (`ResolveReviewItem`). A failing review list leaves the listing queue unchanged.

Dates and times are always shown in `Asia/Ho_Chi_Minh` through `src/domain/dateTime.ts`; `src/domain/dateTimeUsage.test.ts` fails when another file formats a date. A `datetime-local` value is read and written as Vietnam time by `parseVnDateTimeLocal` and `toVnDateTimeLocal` of `@fe-platform/contract/date-time`, which the helper re-exports. A server action that throws inside `useAsyncAction` is logged in the browser console and shown as one generic error toast (`AsyncActionProvider` in `@fe-platform/ui/adapters/ToastProvider`).

Isolation: `public/robots.txt` disallows everything; `next.config.mjs` sends `X-Robots-Tag: noindex, nofollow`, a CSP with `frame-ancestors 'none'` and `Referrer-Policy: strict-origin-when-cross-origin` on every route; every page also declares `referrer: no-referrer` (`src/app/referrerMetadata.test.ts`). The buyer app has no `/admin` route or link.

The screens keep the `/admin/*` paths on this host so `data-testid`s, roles, links between screens and the e2e page objects did not change.

**Consumes**: only `gateway` (`GATEWAY_URL`), through the clients in `src/lib/gateway/*` (`server-only`), built per request with the caller's token.

Staff (`src/lib/gateway/staff.ts`, `src/features/staff/`): `StaffService.CreateStaff`, `ListStaff`, `GetStaff`, `SetStaffGroups`, `CreateStaffGroup`, `ListStaffGroups`, `UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword`, `SetOwner`. The labels and areas of the permissions are in `src/domain/staffPermissions.ts`, compared with `contracts/testdata/staff-permissions.json` by its contract test.

Evaluation (`src/lib/gateway/eval.ts`, `src/features/eval/`, contract in `contracts/platform/eval/v1/`): `NextTask`, `SubmitLabel`, `CreateBatch`, `ListReviewItems`, `ResolveReviewItem`, `CreateLabeler`. An `InvalidArgument` that names a field becomes that field's error, otherwise the general message; the screens never show words that reveal the evaluation setup (checked by `src/test/forbiddenWords.ts`, whole words, case-insensitive, visible text only).

Platform vouchers (`src/lib/gateway/vouchers.ts`, `src/features/vouchers/`): `VoucherService.ListVouchers` with an empty `seller_id` (platform vouchers, page size 20, cursor in `?cursor=`), `GetVoucher` by code, `CreateVoucher` with scope `PLATFORM` (`promotion` requires the scope `voucher.edit` and writes an audit event before inserting), `DeleteVoucher` ("Xoá voucher", on stopped and ended vouchers; a used one is archived by `promotion`), `DeactivateVoucher` and `UpdateVoucher` (`ends_at`, `quota`; both audited, gated on `voucher.edit` at the gateway). The form validates on the client and again in the Server Action; creating needs a review dialog plus an acknowledgement checkbox, and the success view shows the voucher the service returned. Errors map by code to Vietnamese messages, never the backend text: `ALREADY_EXISTS` on create is "code already used"; `UNAVAILABLE` is split by its `ErrorInfo` reason into audit-down (`AUDIT_UNAVAILABLE`) and promotion-down (`PROMOTION_UNAVAILABLE`), each saying nothing was created or changed; `DEADLINE_EXCEEDED` is "outcome unknown, check the list" (`errorStatus` in `src/lib/gateway/vouchers.ts`). Campaign errors map the same way plus `LISTING_UNAVAILABLE` (`writeFailure` in `src/lib/gateway/campaigns.ts`). Without `voucher.edit` no control for a change is drawn. The open xu are on `/admin/xu`.

Session (`@fe-platform/session`, preset `admin`): cookies `admin_session` (access, `httpOnly`, `sameSite=strict`, `maxAge=1800`) and `admin_refresh` (`maxAge=28800`), no `Domain`, `__Host-` prefix when the request is secure (`COOKIE_SECURE=true` or `X-Forwarded-Proto: https`). `src/middleware.ts` is `createSessionMiddleware` with the admin preset: it refreshes an unusable access cookie once through the refresh cookie and sets `x-pathname` for the login return URL. The buyer cookies `session`/`agora_refresh` are ignored here, so signing in or out of one app does not touch the other. A login whose `AuthResult.must_change_password` is set also gets the flag cookie `<access cookie>.mcp` (value `1`, refresh-cookie options), deleted by the next normal login or a successful `ChangePassword` (`mustChangeCookieName` in `src/lib/gateway/session-cookie.ts`, `src/features/auth/actions.ts`, `src/features/auth/changePasswordActions.ts`).

## 2. Events

None.

## 3. Run

```bash
npm ci --ignore-scripts   # once, from the repository root (one npm workspace)
cd apps/admin
npm run proto          # generates the client in packages/web/contract (gitignored)
npm run dev            # http://localhost:3002
npm run check          # biome + tsc + token lint + boundaries + vitest
npm run build
docker build -t agora-admin:local -f Dockerfile ../..   # context is the repository root
```

The tests need Node >= 22.12 (vitest 5, jsdom 26, the versions `packages/web` uses).

`@fe-platform/tokens`, `ui`, `contract`, `gateway-server`, `session`, `checks` and `config` are packages of the npm workspace at the repository root (`docs/frontend/adr/FE-0009-one-npm-workspace.md`): a change in `packages/web/` is used here at once, with nothing to pack or copy. There is one `package-lock.json`, at the root. `Dockerfile.dockerignore` is the allow-list of the image build.

| Variable | Read at | Default | Meaning |
|---|---|---|---|
| `GATEWAY_URL` | runtime | `http://127.0.0.1:8080` | Gateway base URL for server-side calls |
| `NEXT_PUBLIC_GATEWAY_URL` | build | `http://localhost:8080` | Gateway origin allowed in the CSP `connect-src` |
| `TRUSTED_PROXY_HOPS` | runtime | `1` | Reverse proxies in front of this server, for the client IP sent at login |
| `COOKIE_SECURE` | runtime | unset | `true` forces `Secure` and the `__Host-` prefix on the admin cookies (TLS environments only) |

There is no `NEXT_PUBLIC_*_APP_URL`: the admin app links to neither the buyer nor the seller app, and neither of them links here. `build` settings are build args of the `Dockerfile` and are fixed in the image: a value in the container environment has no effect. `packages/web/scripts/app-settings.test.mjs` compares this table, the `Dockerfile` and compose.

Local stack (from the repo root; the gateway has no `depends_on` link, so start it too):

```bash
docker compose up --build admin gateway   # plus the services the screen needs
```

Checks: `npm run check`, which the CI runs; `npm run build` runs with the image after the merge.

## 4. Spec and verification

- OpenSpec changes (in `openspec/changes/archive/`) `team-frontend-admin-app`, `team-frontend-admin-vouchers`, `team-frontend-admin-campaigns`, `team-frontend-layout-admin-ops`, `team-frontend-layout-admin-promo`, `admin-insights-panels`, `admin-kyc-queue`, `eval-admin-labeling-ui`, `admin-payout-queue`, `admin-review-moderation`, `staff-groups-voucher-team`.
- Feature manifest: `FEATURES.yaml` in this directory (463 entries, `grep -c '^  - id:' FEATURES.yaml`: those moved from `apps/buyer/FEATURES.yaml`, every entry routed under `/admin` or verified by a test in this app, plus the dispute-cases browser scenarios). Gate: `make -C e2e features-check`.
- E2E: admin page objects set `base_url_setting = "admin_base_url"` (`ADMIN_BASE_URL`, default `http://localhost:3002`) and seed the `admin_session` cookie (`e2e/tests/e2e/flows/auth_flow.py`).

## 5. Known gaps

- `/admin/users` labels an erased account (`USER_STATUS_DELETED`) "Đã xóa" and shows no status form for it, but the status filter does not offer that status.
- `/admin/eval/labelers` and `/admin/eval/batches` have no entry in the navigation (`menu: false` in `src/domain/areas.ts`); an admin opens them by URL.
- Duplicated with `apps/buyer` until shared pieces move to `packages/web` (plan step D): `src/features/auth/{LoginForm,actions}` (their helpers are shared: `@fe-platform/session`), `src/features/dispute/` (resolve action, allowed actions).
- `/admin/campaigns/new`, the campaign edit form and `/admin/plans` have no e2e scenario; they are tested with an in-memory Connect transport only. The campaign list, its filter and cancel do have one (`e2e/tests/e2e/features/promo/promotion_admin_campaigns.feature`).
- Ingress is not limited to a VPN or IP allow-list (gitops, FE-0006 open risk). `dev` and `staging` run this app over https with `COOKIE_SECURE` and build addresses of their own (`infra/gitops/envs/<env>/services/admin.yaml`); `staging` has no admin account yet, so only its login page works.
- Locally the gateway trusts this app (`TRUSTED_PROXIES` in `infra/compose/services.yaml`); `dev` and `staging` do too (`infra/gitops/envs/<env>/services/gateway.yaml`). `infra/gitops/services/gateway.yaml` names only `buyer`, so an environment that runs this app without that setting records the pod IP instead of the operator's browser IP on admin login and refresh.
- `OTEL_SERVICE_NAME` defaults to `buyer`; `dev` and `staging` set it to `admin`.
- No single sign-on by design (FE-0006): the buyer-seller hand-off (`@fe-platform/session` `createHandoffHandler`/`startHandoff`) throws for the admin preset, so an operator always signs in here.
