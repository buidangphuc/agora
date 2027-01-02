# buyer

Next.js 15 (App Router, SSR, `output: "standalone"`) buyer app of the marketplace, one of four apps (buyer `:3000`, `seller` `:3001`, `admin` `:3002`, `shipping` `:3004`; FE-0006, ADR-0028). It is the **UI shell**: it renders pages, shapes data for display and holds the `httpOnly` session cookie. It owns no business capability, no database and no Kafka topics. Each feature's logic lives in the service that owns the capability (identity, listing, order, search, ...).

Status: deployed (compose service `buyer`, port `:3000`). Stack: React 19, Tailwind 3, Connect-ES (`@connectrpc/connect-node`), OpenFeature + Flipt, Biome, Vitest.

## 1. Contract

**Serves** (no gRPC/Connect server; HTTP only):

| Surface | What | Authorization |
|---|---|---|
| 24 pages under `src/app/(shop)` and `src/app/(checkout)` | Buyer, account, chat, assistant, checkout (route groups below); the seller centre is `apps/seller` and the admin screens are `apps/admin` | Per page/layout, from the gateway scopes in the session JWT |
| `GET`/`HEAD`/`POST /auth/handoff` | SSO hand-off landing (`src/app/auth/handoff/route.ts`, `createHandoffHandler` from `@fe-platform/session`): `GET ?code=&next=` peeks the code (`PeekHandoffCode`, target `BUYER`) and renders a "Tiếp tục với tài khoản ..." confirmation form; `POST` (same-origin only) redeems it (`RedeemHandoffCode`), sets `session`/`agora_refresh` and redirects to `next`. A failure redirects to `/login?next=` (a cross-origin `POST` to plain `/login`). The middleware adds `no-store`, a `default-src 'none'` CSP and `X-Frame-Options: DENY`, and the access log writes `code=REDACTED` (`src/lib/access-log.ts`) | Public; the code is the credential |
| `GET /robots.txt` | `src/app/robots.ts`: allows `/`, disallows `/account`, `/cart`, `/checkout`, `/seller`, `/admin`, `/login`, `/register`, `/chat`, `/notifications`, `/favorites`, `/dev`, `/api/`; points at `/sitemap.xml`. The private routes also set `robots: noindex, nofollow` in their layouts | Public |
| `GET /sitemap.xml` | `src/app/sitemap.ts` (`revalidate = 3600`): `/`, the legal pages, `/search?category=<id>` per category, `/listing/<id>` for up to 5000 published listings (`src/lib/gateway/sitemap.ts`, newest first, pages of 50) and `/shop/<shop id>` for their sellers (the seller id for a seller without a shop); a failed read yields a shorter sitemap, not an error | Public; anonymous fallback |
| `GET /api/suggest?q=` | Search type-ahead, proxies `suggest` | Public; 502 with an empty list when the gateway call fails, and a log line with the kind of the error but not the query |
| `POST /api/ads/click` | Sponsored-slot click beacon (`src/app/api/ads/click/route.ts`, sent by `src/features/ads/SponsoredClickGuard.tsx` via `sendBeacon`): body `{token}` is the slot's impression token, forwarded to `SponsoredService.RecordAdClick` (`recordAdClick` in `src/lib/gateway/promotion.ts`); always 204 for a well-formed body, charged or not; `GET` returns 405 | Public; session forwarded so the server skips a seller's own click; 400 on a missing or malformed token |
| `GET /api/analytics/identity` | GA4 `user_id` from the verified principal (see GA4 via GTM) | Consent-gated; 204 when `GA4_USER_ID_HMAC_KEY` is unset |

Route groups and page-level gates:

| Group | Routes | Gate |
|---|---|---|
| `(shop)` public | `/`, `/search`, `/listing/[id]`, `/shop/[id]`, `/vouchers`, `/s/[code]` (share-link redirect; referral links set the `agora_ref` cookie and go to `/register?ref=`), `/login`, `/register`, `/verify-email`, `/forgot-password`, `/reset-password`, `/cart`, `/assistant`, `/[slug]` legal pages (`(legal)/[slug]`, one per `content/legal/*.md`: `dieu-khoan-su-dung`, `chinh-sach-bao-mat`, `dieu-khoan-nguoi-ban`, `chinh-sach-doi-tra`, `giai-quyet-khieu-nai`, `hang-cam-kinh-doanh`, `quy-che-hoat-dong`; any other slug is `notFound()`), `/thong-bao-du-an` (full text of the project notice) | no page-level redirect (the gateway still scopes the data) |
| `(shop)` signed-in | `/favorites`, `/chat`, `/notifications`, `/account/{orders,orders/[id],addresses,following,referral,security,privacy}` | redirect to `/login` without a session |
| `(shop)` | `/chat/[id]` | redirects to `/chat?thread=<id>` |
| `(shop)/dev/ui` | UI component gallery | `notFound()` when `NODE_ENV=production` |
| `(checkout)` | `/checkout`, `/checkout/pay/[id]`, `/checkout/pay/mock/[attemptId]`, `/checkout/pay/return` | `/checkout` redirects to `/login` if anonymous and to `/cart` if the cart is empty. The pay page starts one payment for all unpaid orders of the checkout; `mock` plays the page of the provider; `return` shows the result it reads with `GetPaymentAttempt` |

There is no `/admin` route and no link to one (FE-0006): the admin screens live in `apps/admin` on its own host, `/admin` here is the standard 404, and `src/app/admin-isolation.test.ts` fails the build on any `/admin` route or link.

**Consumes**: only `gateway` (`GATEWAY_URL`), through `@connectrpc/connect-node` clients over HTTP/1.1. All RPC code lives in `src/lib/gateway/*` (`server-only`); pages and `src/features/*` import from there. Clients are built per request with the caller's token (`makeClients(token)`), so the bearer is never a process singleton and never reaches the browser. Public reads retry once without the bearer (`anonymousFallback`) so a stale session degrades to anonymous browsing. `src/middleware.ts` refreshes an unusable `session` cookie once via the `agora_refresh` cookie before render; if the refresh fails with `Unauthenticated` or `PermissionDenied` both cookies are cleared, and a transient failure renders anonymous while keeping the refresh cookie.

Generated services in use (`@fe-platform/contract/platform/*`, from `contracts`): search, listing, identity (Auth, Address, Privacy, Session), engagement, order (Cart, Order), logistics, payment, chat, ai, eval (Feedback: the assistant reply thumbs, sent only for a signed-in buyer with analytics consent through `recordAssistantFeedbackAction` in `src/features/assistant/actions.ts`), recommendation, promotion (Voucher, FlashSale, Sponsored), notification, plus referral, sharing and verification in their own `src/lib/gateway/*.ts` modules. `@fe-platform/contract` also holds the audit and analytics clients; this app does not use them (the admin and seller apps do). The gateway forwards each RPC to the owning service.

`/login` takes `?next=<path>` (the seller app's links) or `?returnUrl=`, both checked by `safeReturnUrl`; `next` wins.

Payment methods: the checkout offers the methods that `ListPaymentMethods` returns (`offeredOptions` in `src/features/order/domain/paymentOptions.ts`), and cash on delivery only when the call fails. A `?pay=` that is not offered becomes cash on delivery, and the confirm step says so.

Order list: `/account/orders` marks an order "Đặt cùng lúc với đơn khác" when another order on the shown page has the same `checkout_id` (`src/features/order/OrderList.tsx`).

Refunds: the tab "Trả hàng / Hoàn tiền" of `/account/orders/[id]` draws every cancel, return and goodwill refund from one `ListOrderUndos` (`src/lib/gateway/undos.ts`); stage, amounts, deadline and buttons come from it, and a failed read offers no act. The dispute button follows `allowed_actions` only; a dispute of `ListOrderDisputes` stands in the card of its return, and one without a card below the cards, drawn when there is one or the read failed. A failed read is `ReadFailure` (`src/components/ReadFailure.tsx`); an action that cannot be undone asks in `ConfirmDialog`. The dispute form sends a reason code, a note (required for "Khác") and evidence. Review and dispute pictures go through `src/components/PictureField.tsx` and `src/lib/upload`: an address of `CreatePictureUpload`, then a `PUT` from the browser to the store; the app shows them by `media_links` and `evidence_links`. The forms for a return and a cancel show the amounts of `QuoteUndo` (`src/features/order/undoActions.ts`). A return asks for goods by line or for an amount without goods; `order` says what is left, and the form computes no limit or amount. `ReturnRequestForm` (`src/features/order/ReturnRequestModal.tsx`) stands above the branches of the order page, so a failed read keeps the open form and its request key, and a repeat after a lost answer makes no second claim. The page does not call `payment`. `/notifications` lists, counts and marks only the notices of the audience BUYER.

Forms: a failed action shows its words beside the control (`src/components/ActionError.tsx`) and no error toast is raised (`src/app/noErrorToast.test.ts`). Limits come from `FIELD_LIMITS`; the shipping range and free-shipping threshold come from `CalculateShippingFee`, the age limit of a referral code from `GetMyReferral`, brand names from `ListBrands`.

Saved hearts: `FavoritesProvider` in the `(shop)` layout reads the saved ids of a signed-in buyer once after the page is shown (`savedListingIdsAction`, `ListFavorites` in pages of 100) and stops at 500 ids (`SAVED_IDS_LIMIT` in `src/features/engagement/domain/savedIds.ts`), so a card of a listing saved beyond them shows an empty heart. The product page and `/favorites` name their saved listings themselves; a collection view does not, because a collection may hold a listing that is not saved. A guest causes no call and goes to the login on a click.

Shipping: the "Vận chuyển" row of `/listing/[id]` names the sending province of the listing ("Gửi từ", for every visitor, left out when unknown) and asks `CalculateShippingFee` with that province and the province of the default address. `/account/orders/[id]` shows "Gửi từ" and "Dự kiến giao" when the order has them, no promised day once cancelled. For an order with a tracking number it reads the parcel with `GetTracking`, and it offers receipt and return only after delivery.

Login: `/login` takes a phone number or a confirmed email address, `/register` a phone number, an email address and an optional display name; `@fe-platform/session/credentials` holds the rules of `identity`. `/account/security` shows the phone number and edits the display name (`src/features/account/ProfileBlock.tsx`). A `ResourceExhausted` login asks to wait a few seconds.

Account email: the sign-up form requires an address (`validateEmail` in `@fe-platform/session/credentials` holds the rules of `identity`). `/account/security` shows the confirmed and the pending address, changes it with the current password and sends the link again (`src/features/account/EmailBlock.tsx`). The mailed link opens `/verify-email#token=...`: the page removes the fragment from the address, keeps the token in memory and calls the public `ConfirmEmail` without the session only when the user presses the button.

Shop names come from `shop` (`src/lib/gateway/shops.ts`, `BatchGetShops` by owner id, 100 per call) on every screen; without a shop or an answer the label is "Shop #" and six characters of the owner id. `/shop/[id]` accepts a shop id, an owner id or a slug, redirects the last two to the shop id with the query kept (in the layout, before `loading.tsx` streams), draws the value as an owner id when there is no shop, and offers a retry when `shop` does not answer. A closed or suspended shop shows its name and "Cửa hàng hiện không hoạt động" only, without reason or products, with `noindex`.

Forgotten password: both login pages link to `/forgot-password`, which calls the public `RequestPasswordReset` and shows the same confirmation for every phone number or email address. `src/app/(shop)/forgot-password/field.ts` is the only place with the name and the label of its field. The mailed link opens `/reset-password#token=...`, which removes the fragment as `/verify-email` does (`src/features/auth/useFragmentToken.ts`) and posts the token with the new password; success leads to `/login` without a session.

Dates and times are always shown in `Asia/Ho_Chi_Minh` through `src/domain/dateTime.ts`; `src/domain/dateTimeUsage.test.ts` fails when another file formats a date, and `date-time-usage.test.ts` does the same for the shared mappers in `@fe-platform/contract`. A server action that throws inside `useAsyncAction` is logged in the browser console and shown as one generic error toast (`AsyncActionProvider` in `@fe-platform/ui/adapters/ToastProvider`).

Errors of server actions: the words of a refusal come from `refusalText` and `errorText` (`@fe-platform/contract/views/refusals`) by its `ErrorInfo` domain and reason; where an action has no words it keeps its own text by status or shows `GENERIC_ERROR_MESSAGE`, never the backend message. The buyer saves a public voucher on `/vouchers` (`SaveVoucherButton`, `SaveVoucher` / `UnsaveVoucher`; a visitor goes through the login page); saved vouchers come back in `ListMyVouchers`, are listed first in the cart dialog, and at checkout a saved shop voucher is offered only in the slot of its shop. A refused voucher is not an error: both voucher dialogs show the text of its `VoucherRefusal` from `voucherRefusalText` (`@fe-platform/contract/views/voucher-refusals`), and a generic text for a value that the build does not know.

Login/register forward the browser IP and user agent to the gateway (`@fe-platform/gateway-server`): the `X-Forwarded-For` entry `TRUSTED_PROXY_HOPS` places from the right, never the client-controlled leftmost one. The gateway trusts it only from the frontend servers (`TRUSTED_PROXIES`: `buyer,seller,admin` in compose, `buyer` in `infra/gitops/services/gateway.yaml`).

Session (`@fe-platform/session`, preset `buyer`): login stores the JWT in cookie `session` (`httpOnly`, `sameSite=lax`, `path=/`, `maxAge=3600`) and the rotating refresh token in cookie `agora_refresh` (`maxAge=2592000`, 30 days; `src/features/auth/actions.ts`, `src/lib/gateway/session-cookie.ts`). The server attaches the access token as `Authorization: Bearer`. Both cookies are `secure` when `COOKIE_SECURE=true`, or else only when the request carries `X-Forwarded-Proto: https`; the names never carry a `__Host-` prefix. `src/middleware.ts` is `createSessionMiddleware` from the package: it refreshes an unusable access cookie once through the gateway, clears both cookies on `Unauthenticated`/`PermissionDenied`, and renders anonymous on a transient failure.

## 2. Events

None produced or consumed over a broker. The browser sends a best-effort tracking beacon batch directly to the **gateway** `POST {NEXT_PUBLIC_GATEWAY_URL}/api/track` (`packages/web/analytics/src/queue.ts`: `sendBeacon`, else `fetch` with `keepalive` and `credentials: include`; batches of 20 or every 2 s). The first page of `/search` and the home feed render up to two labelled sponsored slots (`src/features/ads`, fail-open, deduped against organic items). On `/search` the result grid tags its impression and click beacons with `placementId` `search_results`, `impressionId` (the search response `request_id`, omitted when empty) and `modelVersion` (`src/features/search/SearchBlocks.tsx`). The other browser-to-gateway call is the live stream of an open conversation, `GET {NEXT_PUBLIC_GATEWAY_URL}/api/events/live?room=chat:<id>` (`src/features/chat/liveThread.ts`): each hint reads the newest page again through the server action; the poll runs every 30 s while the stream is open and every 4 s while it is not. An optional GTM dataLayer destination loads only if `NEXT_PUBLIC_GTM_ID` is set at build time; its `page_location` never holds the URL fragment.

## 3. Data

No database, no migrations. State is the session cookie plus whatever the gateway returns.

## 4. Configuration

Read by the code (see `.env.example`; there is no drift gate for this repo):

| Var | Read at | Default | Used in |
|---|---|---|---|
| `GATEWAY_URL` | runtime | `http://127.0.0.1:8080` (must be http/https or startup throws) | `@fe-platform/gateway-server` |
| `NEXT_PUBLIC_GATEWAY_URL` | build | `http://localhost:8080` (browser-visible) | `@fe-platform/analytics`, `src/features/chat/liveThread.ts` |
| `FEATURE_FLAGS_ENABLED` | runtime | `true` (anything but `false` enables) | `src/lib/flags/config.ts` |
| `FLIPT_ADDR` | runtime | `flipt:8080` (`http://` prepended if missing; Flipt REST port) | `src/lib/flags/config.ts` |
| `COOKIE_SECURE` | runtime | unset (`true` forces the `Secure` cookie attribute; server-only, TLS environments only, never plain http; unset keeps the `X-Forwarded-Proto` rule) | `@fe-platform/session` via `src/lib/gateway/session-cookie.ts` |
| `TRUSTED_PROXY_HOPS` | runtime | `1` (values below 1 or non-numeric fall back to 1) | `@fe-platform/gateway-server` |
| `NEXT_PUBLIC_GTM_ID` | build | empty, GTM disabled | `src/lib/analytics/destinations/gtm.ts` |
| `NEXT_PUBLIC_MEDIA_BASE_URL` | build | `http://localhost:9000/listing-images` | `src/lib/media.ts` |
| `NEXT_PUBLIC_SELLER_APP_URL` | build | `http://localhost:3001`; every link to the seller app goes through `src/domain/apps.ts`. "Kênh Người Bán" (`SellerChannelLink`) first mints a hand-off code for the seller app (`CreateHandoffCode`) and opens its `/auth/handoff`; without a usable session or on any error it falls back to `sellerEntryUrl()`, the seller `/login?next=/seller` | `src/domain/apps.ts`, `src/features/handoff/` |
| `NEXT_PUBLIC_SITE_URL` | build | `http://localhost:3000` (`/robots.txt` is static, so every environment needs its own build arg); public origin for canonical, Open Graph, `robots.txt` and `sitemap.xml` URLs; trailing slash removed; never taken from the `Host` header | `src/lib/seo.ts` |
| `NEXT_PUBLIC_LEGAL_TERMS_VERSION` | build | `2026-11` (1-32 chars); must equal a value in identity `LEGAL_TERMS_VERSIONS` and the `version` of `content/legal/dieu-khoan-su-dung.md` | `src/features/auth/actions.ts`, `src/features/legal/` |
| `NEXT_PUBLIC_PRIVACY_POLICY_VERSION` | build | `2026-11` (1-32 chars); must equal a value in identity `PRIVACY_POLICY_VERSIONS` and the `version` of `content/legal/chinh-sach-bao-mat.md` | `src/features/auth/actions.ts`, `src/features/legal/` |
| `NEXT_PUBLIC_BUYER_APP_URL` | runtime | `http://localhost:3000`; this app's own origin, checked against the `Origin` of a hand-off `POST` | `src/features/handoff/config.ts` |
| `NEXT_PUBLIC_APP_ENV` | build | unset; `staging` turns on GA4 `debug_mode` | `src/lib/analytics/destinations/gtm.ts` |
| `GA4_USER_ID_HMAC_KEY` | runtime | unset (server-only secret): `user_id` disabled, `/api/analytics/identity` returns 204 | `src/lib/analytics/ga4/userId.ts` |

`build` settings are build args of the `Dockerfile` and are fixed in the image: a value in the container environment has no effect. `packages/web/scripts/app-settings.test.mjs` compares this table, the `Dockerfile` and compose. `.env.example` omits only the secret `GA4_USER_ID_HMAC_KEY`. Feature flags are evaluated server-side only.

### GA4 via GTM

No secret values are committed; set them per environment.

- **`GA4_USER_ID_HMAC_KEY`**: server-only runtime secret. Never `NEXT_PUBLIC_*`. Unset: `/api/analytics/identity` returns 204 and `user_id` is disabled.
- **Build-time args**: `NEXT_PUBLIC_GTM_ID`, `NEXT_PUBLIC_APP_ENV` (`staging` turns on `debug_mode`), `NEXT_PUBLIC_GATEWAY_URL`, `NEXT_PUBLIC_MEDIA_BASE_URL`. All are inlined at `next build` and also feed the Content-Security-Policy, so every environment needs its own image (`docker build --build-arg NEXT_PUBLIC_GTM_ID=... --build-arg NEXT_PUBLIC_APP_ENV=...`). Never promote a staging image to prod.
- **GTM container**: import `analytics/gtm-container.json` into the environment's GTM workspace and fill the `GA4 Measurement ID` constant. It has two config tags: one on page load, and `ga4_identity` with `send_page_view` false.
- **Identity flow**: `GET /api/analytics/identity` calls gateway `GET /api/session/principal` (verified bearer), then HMACs the principal into the GA4 `user_id`. Consent-gated: nothing is sent without analytics consent, and a withdrawal pushes `user_id: null` once when an id was pushed before.
- **CSP**: built at build time from the args above; `frame-ancestors 'none'` forbids framing any page. Google hosts (GTM, GA4) are allowed only when `NEXT_PUBLIC_GTM_ID` is set; the gateway and media origins are always allowed. Dev adds `unsafe-eval` and `ws:` for HMR.

## 5. Run locally

Root compose (from the repo root; service `buyer`, `:3000`; it needs the gateway at `:8080`, which has no `depends_on` link, so start it too):

```bash
docker compose up --build buyer gateway   # plus the services you need
```

The `seller` (`:3001`) and `admin` (`:3002`) apps are separate compose services; start them only when a journey crosses into them.

Standalone dev (needs a gateway on `GATEWAY_URL`):

```bash
npm ci               # once, from the repository root (one npm workspace)
cd apps/buyer
npm run proto        # buf generate, required before dev/build/tsc/test
npm run dev          # http://localhost:3000
```

## 6. Build, test and lint

| Command | Does |
|---|---|
| `npm run proto` | Generates the client of all frontends from `contracts` into `packages/web/contract/src/generated/` |
| `npm run dev` / `build` / `start` | Next dev server / production build / serve the build |
| `npm run typecheck` | `tsc --noEmit` |
| `npm test` | `vitest run` (jsdom; base config and setup from `@fe-platform/config`) |
| `npm run check` | **PR gate**: `biome check .` + `tsc --noEmit` + `fe-checks tokens` + `fe-checks ui` + `fe-checks boundaries` + `vitest run` |

`UI_SYSTEM_DESIGN.md` section 7 requires `npm run check` on every PR touching this repo. The tests need Node >= 22.12 (vitest 5, jsdom 26, the versions `packages/web` uses); the Dockerfile uses node 22.

### UI system

Three tiers, documented in `docs/architecture/UI_SYSTEM_DESIGN.md`: primitives in `@fe-platform/tokens` (`packages/web/tokens`), semantic aliases (`bg-action-primary`, `text-text-primary`, ...) that `@fe-platform/config/tailwind`, re-exported by `tailwind.config.ts`, writes to `:root` as CSS variables, and components in `@fe-platform/ui/adapters/*` (shared with the other apps) and `src/components/ui/`. `fe-checks tokens` (`@fe-platform/checks/tokens`) fails on raw hex, `rgb()/hsl()` literals, arbitrary Tailwind values (`text-[9px]`) and literal inline-style colours in `src/**/*.tsx` (excluding `src/generated`); exempt a line with a `tokens-allow: <reason>` comment. `fe-checks ui` refuses copies of the shared parts (`packages/web/checks/src/ui.mjs`, exceptions with their cause in `EXCEPTIONS`). Browse components at `/dev/ui` (dev only). Shell chrome (header, disclaimer banner, floating chat) is `src/components/shell/ConsumerShell.tsx` (below `lg` the utility row gives way to `MobileMenu`; account links are in `shellLinks.ts`); the cart, checkout and product bars are `BottomBar` of `@fe-platform/ui`; `FloatingChatBubble` is in `src/components/ui/`, `ToastProvider` in `@fe-platform/ui/adapters`.

## 7. Spec and verification

- Feature manifest: `FEATURES.yaml` (1201 features: 94 `automated`, 1107 `not-testable`, 0 `planned`). The frontend owns only presentational and cross-cutting journeys; capability journeys live in the owning repo's manifest. Seller and admin entries live in `apps/seller/FEATURES.yaml` and `apps/admin/FEATURES.yaml`.
- E2E: `e2e` (pytest-bdd + Playwright) drives `buyer:3000` through the gateway `:8080`. Gates: `make -C e2e features-check` and `make -C e2e spec-check CHANGE=<id>`.
- Changes are specified through OpenSpec (`openspec/changes/<id>`), then `FEATURES.yaml`, then e2e, then `npm run check`, per the root README's ASDLC.

## 8. Gotchas

- `packages/web/contract/src/generated/` is gitignored; run `npm run proto` after clone and after every contract change. Never hand-edit it.
- The contract is `contracts` (ADR-0021). Change it there and regenerate. A package this unit starts to use
  also goes in the `paths` of `packages/web/contract/buf.gen.yaml`.
- The words of a notice, of the stage of a refund and of an amount of money are in `@fe-platform/contract/views/{notifications,undos,money}`; `mapNotification` is the only mapper of a notice.
- `src/lib/gateway/*` and `@fe-platform/gateway-server` are `server-only`; do not import them from client components. Shared view types and mappers are in `@fe-platform/contract/views/*` (`docs/frontend/adr/FE-0010-contract-and-gateway-server-packages.md`).
- The gateway answers Unauthenticated to any invalid bearer, even on public RPCs; use `anonymousFallback` for public reads.
- `NEXT_PUBLIC_*` settings are read at build or at runtime as the table in section 4 says. In the e2e stack `NEXT_PUBLIC_GTM_ID` is set as a build arg so `window.dataLayer` initialises.
- UI copy is mostly Vietnamese, including the disclaimer banner in `ConsumerShell.tsx`.

## 9. Known gaps

- `/seller*` and `/sell` moved to `apps/seller` (`:3001`) and are a 404 here (`src/app/sellerRoutes.test.ts`).
- SSO covers the buyer and seller apps only (one-time hand-off code); the admin app is excluded by design, and logout still clears only this app's cookies.
- `NEXT_PUBLIC_BUYER_APP_URL` is read at runtime and defaults to `http://localhost:3000`: any other host must set it in the container environment, or every hand-off `POST` is refused (`src/features/handoff/config.ts`; `tools/devenv/agora_env.py` sets it for feature environments).

## 10. Links

- Rules: root `AGENTS.md` (Rule 1: frontend talks only to the gateway; port table: buyer `:3000`, seller `:3001`, admin `:3002`).
- `docs/architecture/UI_SYSTEM_DESIGN.md`, `docs/architecture/ARCHITECTURE.md`.
- ADRs: `docs/adr/0001-proto-distribution.md`, `0003-auth-model.md`, `0006-rs256-jwks-auth.md`; the three-app split is `docs/frontend/adr/FE-0006-three-apps-on-the-platform.md`.

## 11. Shared platform packages

`@fe-platform/tokens`, `ui`, `contract`, `gateway-server`, `session`, `analytics`, `checks` and `config` are packages of the npm workspace at the repository root (`docs/frontend/adr/FE-0009-one-npm-workspace.md`): a change in `packages/web/` is used here at once, with nothing to pack or copy. There is one `package-lock.json`, at the root. The image builds from the repository root (`docker build -f apps/buyer/Dockerfile .`, after `npm run proto`); `Dockerfile.dockerignore` is its allow-list. `dev` and `build` first run `packages/web/scripts/patch-next.mjs`, which patches the shared `next`. The components of `@fe-platform/ui/adapters/*` are facades over `@fe-platform/ui` (`Modal` wraps its Dialog, `ToastProvider` its Toast) and keep their props, roles and `data-testid`s; the tailwind colours come from `@fe-platform/tokens`.
