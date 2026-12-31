# Packages of logistics, wave 1

Details for [plan.md](plan.md). Rules for the builders: `.claude/skills/wave-build/RULES.md`. The files held by the money design are listed at the top of [../typed-codes/packages.md](../typed-codes/packages.md); no package here edits them before M4.

| Package | Waits for |
|---|---|
| L1 contract, L2 service | C1 of typed codes |
| L4 app | L2 |
| L3 order, L5 buyer and seller, L6 names | M4 of the money design, L2 |

L1, L2 and L4 can merge before L3: without the new fields of `OrderShipped` no parcel is created, so nothing changes for users.

## L1. Contract

Only additions.

1. `contracts/platform/logistics/v1/logistics.proto`
   - `ParcelState` { AWAITING_PICKUP, PICKED_UP, IN_TRANSIT, OUT_FOR_DELIVERY, DELIVERED, DELIVERY_FAILED, RETURNING, RETURNED, CANCELLED, LOST, DAMAGED }; `ParcelDirection` { TO_BUYER, TO_SHOP }; `ParcelReason` { NO_ANSWER, REFUSED, WRONG_ADDRESS, RESCHEDULED, PICKUP_FAILED, OTHER };
     `MoveRefusal` { VERSION_CHANGED, MOVE_NOT_ALLOWED, REASON_REQUIRED, NOT_FOUND }.
   - `Parcel`: code, direction, order id, return id, buyer id, seller id, shop id, state, version, attempts, from and to province, amount to collect, goods value, promised, last moved and delivered times, `allowed_moves` (repeated `ParcelState`, computed by the server).
   - `ParcelEvent`: version, state, reason, note, time. The actor id is returned to staff only.
   - RPCs: `ListParcels` (filter by states, province, shop, dates, late, stuck; page token; exact search by code or order id), `GetParcel`, `GetParcelStats`, `MoveParcel`, `MoveParcels` (at most 50, one result per parcel with a refusal or the parcel), `GetTracking` (by code or order id; no actor, no note).
   - Event `ParcelMoved`: code, direction, order id, return id, buyer id, seller id, state, version, reason, attempts, amount to collect, time. `logistics.events` is keyed by order id.
2. `order.proto`: on `OrderShipped` the fields shop id, from and to province, payment method, amount to collect, goods value, currency, promised time. Filled by L3. Cancel reasons PARCEL_RETURNED, PARCEL_LOST, PARCEL_DAMAGED, PICKUP_FAILED on `CancelReason`; `Order.delivered_at`. The comment says that a buyer can never send
   these four reasons; `CancelOrder` refuses them today only by a list, so L1 adds them to that list in `internal/rpc/order.go` with a red test. That file is not held.
3. Permissions `shipment.view`, `shipment.edit` (area `shipping`): the JSON list, `staffperm`, the labels of admin. Audit action `parcel.move`, target `parcel`.
4. `GetDeliveryDetails` of `order` comes with L3.

**Proof.** Contract tests; the guard on fixed sets stays green without a new entry in its allow list, except for the parcel code.

## L2. The service

`contexts/logistics/logistics`, port 50069, database `logistics_db`, by the skill `new-go-service` (read `.claude/skills/new-go-service/SKILL.md` and do every step, a new context included). Stub nothing that the skill lists.

1. Tables `parcels`, `parcel_events`, `cod_cash`, `processed_events`, outbox, as in `design.html`. States and reasons are the text of `enumtext` with a CHECK. One parcel to the buyer per order; `parcel_events` unique on (code, version) and on (code, request key); `cod_cash` has the code as key and its amount never changes. No name, phone, street or note about
   a person; the note of a move is at most 200 characters.
2. One table of moves in the domain package: from, to, reason needed, final. `allowed_moves` and `MoveParcel` read the same table. The third failed attempt leaves only RETURNING, LOST and DAMAGED.
3. `MoveParcel` checks the permission, writes the audit event first and fails closed, then in one transaction: compare-and-set on state and version, event row, `cod_cash` at DELIVERED when an amount is to be collected, outbox row. The same request key answers the stored result; the same key with another move is refused.
4. Consumer of `OrderShipped`, group `logistics.orders`: makes the parcel once per order. An event without the new fields is acknowledged and logged as skipped, because `order` fills them only from L3 on.
5. Consumer of `UserErased`: buyer and seller ids become the same hash that `shop` uses, with a marker.
6. `GetTracking`: the buyer or the seller of the parcel, or `shipment.view`. Everybody else gets NOT_FOUND, so a guessed code tells nothing.
7. Stuck = not final and no move for 3 days (setting `PARCEL_STUCK_AFTER`). Late = not final and the promised time has passed.
8. Gateway routes for all six RPCs; the five staff RPCs are gated there too.
9. The guard `sqlguard` runs over the store.

**Proof.** Table test of every pair of states; two moves at once on one version: one wins, the other gets VERSION_CHANGED (real store); a redelivered event makes one parcel; audit down: nothing moves; a buyer cannot read the parcel of another one. `make check UNIT=contexts/logistics/logistics` with stores, nothing skipped; `parts.py repo` and
the GitOps tests green.
**Lens for the review.** Races, a move without audit, a second way to change a state, personal data in rows, events or logs, a forgotten form of the new context.

## L4. The app `apps/shipping`

**Goal.** An admin of shipping signs in at `http://localhost:3004` (`https://shipping.<env>.localtest.me` on the cluster), sees every parcel, and moves one or many of them. The app is wired in every place where `apps/admin` is. Brand on screen: Chuồn Chuồn. The web part only has to work: existing components, no new one in `packages/web/ui`.

**Starts from** the integration branch that holds L1, L2 and wave 2 of typed codes. It changes no proto, no Go code and nothing in `apps/admin`, `apps/buyer`, `apps/seller` or `contexts/**`. Line numbers below were read in `agora-logistics` at `681166c65`; look the line up again before editing.

### Shared files and who owns them

| File | Owner while C4c, C6 and L4 run |
|---|---|
| `packages/web/contract/src/views/parcels.ts`, `parcels.test.ts` (new) | L4. All parcel words, vi and en |
| every other file of `packages/web/contract/src`, `views/labels/**` included, and `packages/web/template/**` | C6 |
| `packages/web/session/**`, `packages/web/scripts/*.test.mjs` | L4 |
| `apps/{admin,buyer,seller}/**` | C6 |
| `edge/gateway/**`, code and README | C4c, except the line `CORS_ORIGINS` of `edge/gateway/.env.example` (L4) |
| `units.yaml`, `compose.yaml`, `infra/**`, `.gitea/**`, `tools/**`, `asdlc.config.yaml`, root `package.json`, `package-lock.json`, `AGENTS.md`, `README.md` | L4. C4c and C6 report a wanted line instead of editing |

The parcel tables stay out of `views/labels/{vi,en}.ts`, which C6 creates, so that both packages can be built at once. If the test of C6 walks every enum of the contract, it lists `platform.logistics.v1` as "in `views/parcels.ts`". Whoever merges second checks that.

### 1. Words: `packages/web/contract/src/views/parcels.ts`

- `type Lang = "vi" | "en"`; `SHIPPING_BRAND: Record<Lang, string>`, "Chuồn Chuồn" in both. This is the one constant of section 2 of the plan; L5 and L6 read it too.
- `PARCEL_STATE_TEXT`, `PARCEL_REASON_TEXT`, `PARCEL_DIRECTION_TEXT`, `MOVE_REFUSAL_TEXT`: each `Record<Lang, Record<Enum, string>>`, with `UNSPECIFIED` = "Không xác định" / "Unknown". One lookup function per table; a number that this build does not know gives the text of `UNSPECIFIED`.
- `PARCEL_MOVE_TEXT`: the words of the buttons, by target state ("Giao lại" and "Hoàn về shop" are words for OUT_FOR_DELIVERY and RETURNING from DELIVERY_FAILED).
- `parcels.test.ts`: walks the enums with `proto3.getEnumType`; every value has its own text in both languages, 99 reads as unknown. The pattern is `views/enum-coverage.test.ts`, which stays untouched. The export `./views/*` of `packages/web/contract/package.json` already covers the file, and `buf.gen.yaml:24` already generates logistics.
- Codes stay enums in the app. No component compares a text.

### 2. Session preset: `packages/web/session`

- `src/config.ts:1` `SessionApp` gets `"shipping"`; `:18` a preset: cookies `shipping_session` and `shipping_refresh`, `hostPrefix: true`, `sameSite: "strict"`, 30 min and 8 h as admin, `requiredScopes: ["shipment.view"]`, `/login`, `/forbidden`.
- `src/handoff.ts:29` refuses only `admin`; it must refuse `shipping` too. Red first in `handoff.test.ts`.
- `src/cross-app.test.ts:39,55,142` list the apps: six cookies become eight. `src/config-cookies.test.ts` gets the scope and the strict lifetimes of the preset.

### 3. The app

**Where it starts from.** The template gives the layers of FE-0007 (`page.tsx` loads, `*View.tsx` renders, `domain/` is pure, `lib/` calls). It has no Dockerfile, no `output: "standalone"`, no FEATURES, no README, and its own session cookies. So take the files around the app from `apps/admin`, replace name and port, and take the session from `createSessionServer` of `@fe-platform/session` (`src/server.ts`: `requireAccess`, `guarded`, `attempt`) instead of copying the gateway helpers of admin.

- From admin, adapted: `package.json` (name `shipping`, `-p 3004`, the `@fe-platform/*` ranges `*`), `next.config.mjs`, `tsconfig.json`, `biome.json`, `postcss.config.mjs`, `tailwind.config.ts`, `vitest.config.ts`, `vitest.setup.ts`, `next-env.d.ts`, `.gitignore`, `public/robots.txt`, `src/app/globals.css`, `ci.yaml` (dev auto, staging manual), `Dockerfile` (port 3004, `USER node`, the copy of `contracts/admin-units`), `Dockerfile.dockerignore`, `.env.example`.
- `README.md` with the settings table (`GATEWAY_URL` runtime, `NEXT_PUBLIC_GATEWAY_URL` build, `TRUSTED_PROXY_HOPS`, `COOKIE_SECURE`): `app-settings.test.mjs` and `repo_doctor.py` read it. `FEATURES.yaml` with `repo: shipping`.
- `src/lib/clients.ts` (server only): `auth: AuthService`, `logistics: LogisticsService`. `src/lib/session.ts`: `defineSession("shipping")` and `createSessionServer`. `src/middleware.ts`: `createSessionMiddleware`, `x-pathname`, request id, and an access log that writes `/parcels/[code]` and never the query, because the search holds an order id.
- Sign-in, forced password change, logout and "Không có quyền" as in admin (`src/features/auth`, `src/components/shell`, `src/app/{login,change-password,forbidden}`), with the cookies of this app. A new staff account must change its one-time password, and its scopes are empty until then, so the check for the forced change comes before the check for `shipment.view`. Apps import nothing from each other.
- Root layout: `noindex`, `referrer: "no-referrer"`, title "Chuồn Chuồn | Agora", template `%s | Agora`. `src/app/titleSuffix.test.ts` and `referrerMetadata.test.ts` as in admin.
- `src/lib/provinceName.ts`: the number of the enum to a name through `loadAdminUnits` of `@fe-platform/contract/admin-units` (the pattern is `apps/buyer/src/lib/provinceName.ts`). Dates in `Asia/Ho_Chi_Minh` through `@fe-platform/contract/date-time`. Do not import `views/orders.ts`: C6 and the money steps change it.

**Screens.** All data goes through the gateway to `platform.logistics.v1.LogisticsService` (`edge/gateway/internal/edge/logistics.go`, gates in `policy.go:43-47`).

| Route | Calls | What it shows |
|---|---|---|
| `/` | none | Redirect to `/overview`, `/login`, `/change-password` or `/forbidden` |
| `/overview` Tổng quan | `GetParcelStats` | A number per state (a state missing from the answer is 0), late, stuck, delivered today; each is a link to the filtered list |
| `/parcels` Kiện hàng | `ListParcels`; `MoveParcels` | A tab per state; filters `to_province`, `shop_id`, `created_from`/`created_to`, late, stuck; search by exact code or order id; "Trang sau" with `page_token`; check boxes and one move for at most 50 parcels, with a result per parcel |
| `/parcels/[code]` Chi tiết kiện | `GetParcel`; `MoveParcel` | Code, direction, order id, shop, provinces, amount to collect, goods value, promised day, attempts, timeline with reason, note and actor; one button per entry of `allowed_moves` |
| `/incidents` Sự cố | three `ListParcels`: DELIVERY_FAILED; `stuck_only`; LOST and DAMAGED | "Giao lại" and "Hoàn về shop" when `allowed_moves` has them, stuck parcels, lost and damaged |

- Moves: the app never computes what is allowed. It draws `allowed_moves`; for many parcels it offers the moves that all of them have. The controls need `shipment.edit`, and the server action checks it again.
- A dialog comes before every final state (DELIVERED, RETURNED, CANCELLED, LOST, DAMAGED). A reason is required for DELIVERY_FAILED and CANCELLED (`contexts/logistics/logistics/internal/parcel/moves.go:17-38`); the server still decides, and `REASON_REQUIRED` is shown when it says so. The note takes at most 200 characters.
- `request_key` is made once, when the dialog opens, one per parcel. A second click or a retry after a timeout sends the same keys, so nothing moves twice. `expected_version` is the version on screen; `VERSION_CHANGED` shows its text and loads the parcel again.
- `MoveParcels` answers an error as a whole when one move hits an internal error, although earlier ones are done. The screen then says that some parcels may have moved, reloads, and keeps the keys for a retry.
- `Unavailable` means that the audit trail or the service is down. The text is "Chưa chuyển được, vui lòng thử lại"; it does not claim more.
- Receiver name, phone, street and the items are not in `GetParcel`. They come from `GetDeliveryDetails` of `order`, which L3 adds, so this package shows no empty block for them. Do not call `OrderService.GetOrder`: a shipping admin has no `order.view`.

### 4. Every place that names the admin app and needs a row for shipping

**Workspace and web tests**
- `package.json:11` workspaces; `package-lock.json` through `npm install --package-lock-only --ignore-scripts` at the root.
- `packages/web/scripts/`: `app-config.test.mjs:12` (`shop: false`), `app-css.test.mjs:8`, `app-settings.test.mjs:6`, `patch-next.test.mjs:37`, `workspace.test.mjs:7` (and "three apps" in the name of its test).
- No change: `contracts/consumer_codegen_test.sh:52` and `tools/ci/parts.py:125` find the apps by themselves.

**Unit map and routing**
- `units.yaml`, after `admin` (line 391): `shipping` { path `apps/shipping`, kind web, port 3004, cluster chart, risk [], calls gateway [GATEWAY_URL], specs [shipping-app] }; in `e2e.calls`: `shipping: [SHIPPING_BASE_URL]`.
- `asdlc.config.yaml:41-52`: the auth globs of admin again for `{shipping}`: `src/lib/session*`, `src/lib/clients*`, `src/features/*actions*`. `tools/asdlc/tests/test_units.py:249-267`: one path of each. A glob that matches no tracked file fails, so this comes after the app files.

**Compose**
- `infra/compose/services.yaml`: service `shipping` after `admin` (lines 1008-1020), port `3004:3004`, image `agora-shipping:local`, `restart: on-failure:5`; line 626 `CORS_ORIGINS` gets `http://localhost:3004,http://shipping:3004`; line 638 `TRUSTED_PROXIES` gets `shipping`.
- `edge/gateway/.env.example:71`: the same two origins.

**GitOps**
- New: `infra/gitops/services/shipping.yaml` (copy of `admin.yaml`: port 3004, host `shipping.localtest.me`), `infra/gitops/envs/{dev,staging}/services/shipping.yaml` (`COOKIE_SECURE`, `OTEL_SERVICE_NAME: shipping`, host, `NEXT_PUBLIC_GATEWAY_URL` of that environment).
- `infra/gitops/envs/{dev,staging}/services/gateway.yaml:2-3`: `TRUSTED_PROXIES` and `CORS_ORIGINS`, in the order buyer, seller, admin, shipping, because the test compares the order.
- `infra/gitops/tests/test_frontend_cookie_secure_manifests.py:13` (`APPS`), `:70` (hosts), `:94` (hosts that lead only to themselves), `:109` (ports).
- `infra/gitops/FEATURES.yaml:7146-7147`: the words "three apps" and the list, with the spec scenario of `context-releases`.
- No change: `environments/appsets.yaml` reads the files, and the certificate covers `*.<env>.localtest.me`.

**CI and deploy**
- `.gitea/workflows/ci.yaml:13`, `deploy.yaml:9`, `rollback.yaml:9`: the option `shipping`. `tools/asdlc/tests/test_pipeline.py:419-439` compares these lists with the unit map and is red before.
- `apps/shipping/ci.yaml`. `tools/devenv/{ci,deploy,pipeline}.py` read the unit map and need nothing.

**Local environments and e2e**
- `tools/devenv/envlib/ports.py:11-14`: add 3004 **at the end** of `PORTS`. The place in the tuple gives the host port of a feature environment, so a row in the middle moves the ports of running ones.
- `tools/devenv/envlib/compose.py:19` `FRONTEND_ARGS`; `tools/devenv/envlib/e2e.py:55` `SHIPPING_BASE_URL`; `tools/devenv/release_e2e.py:28` `HOSTS`.
- `tools/asdlc/tests/`: `test_agora_env.py:286`, `test_compose_lint.py:74` and `:96`, `test_release_e2e.py:87`; `test_ci_images.py:91` gets the Dockerfile. The fixture `tests/fixtures/units.yaml` stays.
- `e2e/config/settings.py:48,95` `shipping_base_url`; `e2e/tests/e2e/flows/auth_flow.py:17,40` the cookie `shipping_session` with `host_cookie`, and a sign-in helper of its own. `support/apps.py` stays: page objects set `base_url_setting = "shipping_base_url"`.
- `tools/seed/seed-marketplace.sh`: one group with `shipment.view` and `shipment.edit` and one account "admin vận chuyển" in it, through `StaffService` as `e2e/tests/e2e/support/staff_support.py` does. A second run changes nothing.

**Docs**
- `AGENTS.md:22,45,58,144,168,174,223,267-274` and a row `**shipping**` after line 57 with `:3004` in the last column (`repo_doctor.py` compares it with `units.yaml`).
- `README.md:72,104`; `openspec/config.yaml:12,16`; `docs/agents/project.md:6,14,44`; `docs/architecture/ARCHITECTURE.md:8`; `CONTEXT_MAP.md:41`; `CONTRACT_VERSIONING_GUIDE.md:93`; `SECURITY_AND_RELIABILITY.md:71` and its cookie table; `UI_SYSTEM_DESIGN.md:4,200`; `docs/asdlc/ASDLC-v2.md:106`; `docs/frontend/agents/project.md:31,49`; `docs/frontend/governance/contributing.md:5`; `docs/frontend/adr/FE-0006-three-apps-on-the-platform.md`: one line that ADR-0028 adds a fourth app.
- `infra/cluster/README.md:104,134,173,217`; `infra/gitops/README.md:106` (no VPN or IP limit, true for this host too); `e2e/README.md:13,63,238`, `e2e/AGENTS.md:47`, `e2e/compose/README.md:137`.
- `.claude/skills/docs-sync/SKILL.md:28`, `.claude/skills/proto-change/SKILL.md:31`, `.claude/agents/contract-boundary-reviewer.md:16`: the list of apps.
- Left to the integrator after C6: "one of three apps" in `apps/buyer/README.md:3`.

### 5. Files that a guard hook refuses

`~/.claude/hooks/block-env-files.sh` refuses Read, Edit, Write and Bash on a file named `.env` or `.env.<x>`, unless the name ends in `.example`, `.sample`, `.template` or `.dist`.
- **Refused:** `e2e/env/.env.staging`, the only tracked one. Nobody reads it here; the report asks the owner to check whether it names the admin host and, if so, to add `SHIPPING_BASE_URL=https://shipping.staging.localtest.me`. The release e2e does not need it, because `release_e2e.py` sets the address from GitOps.
- **Allowed by the present hook:** `apps/shipping/.env.example` and `edge/gateway/.env.example`. If a hook still refuses one, put the line in the report, as RULES.md says.
- **Trap:** the hook reads the whole text of a Bash command. `Dockerfile.dockerignore` contains `**/.env*` and `.gitignore` contains `.env`, so a heredoc with them is refused. Copy the files with `cp`, or use the Write tool, which checks only the path.
- Never edit `packages/web/contract/src/generated/**`; `guard-generated.sh` refuses it.

### 6. Spec

OpenSpec change `shipping-app`: a new capability `shipping-app` (access, the four screens, moves, words, no index) and a delta on `context-releases` for the scenario "Every address is the https host of its environment" (`openspec/specs/context-releases/spec.md:956-960`). Every scenario has `VERIFIED BY` and an entry in `apps/shipping/FEATURES.yaml`.

### Done when

1. Red first, each with its line in the report: the hand-off is refused for `shipping`; the parcel tables cover both languages; the workflow options miss `shipping`; a retry of a move sends the same `request_key`.
2. Component tests: each screen in the normal, empty, refused and unavailable state, with `violations` of `@fe-platform/ui/testing/axe`; without `shipment.edit` no control; a final move asks first; a result per parcel for a bulk move with one refusal; an unknown state reads "Không xác định".
3. `npm run check` is green in `apps/shipping` and `packages/web`; `npm run typecheck` in the three other apps; `npm run build -w shipping` through `tools/devenv/buildlock.sh`.
4. `python -m pytest tools/asdlc/tests infra/gitops/tests` and `tools/ci/parts.py repo` are green with `e2e/.venv/bin` first on `PATH`.
5. `grep -rn "apps/admin"` over the files of section 4 shows no list of apps without `shipping`.
6. One new e2e scenario, named in `open` for the integrator: a staff account without `shipment.view` gets "Không có quyền", and one with it sees Tổng quan. Scenarios (a) and (b) of the plan need a parcel, and no parcel exists before L3 fills `OrderShipped`; they come with L3.

**Touches.** `apps/shipping/**`, the two parcel files of the contract package, `packages/web/session/**`, five tests in `packages/web/scripts`, and the rows of section 4.
**Lens for the review.** A move that is sent twice or without a dialog; a rule of the server copied into the app; a cookie shared with another app; an order id or parcel code in a log; a sentence that decides something; a place of section 4 that was missed.

#### L4: decisions and corrections

They win over the text above. Each correction was read in the code by a second reader.

**Decisions.** The parcel page has no receiver, sender and items until L3. "Delivered today" opens the tab DELIVERED. The parcel words stay in `views/parcels.ts`, both languages in one file, and its language type is not exported. The session has the lifetimes of admin.
`units.yaml` gets `specs: []`; the integrator adds the name when the change is archived. The seed has a fixed group, account and local password, looks them up first and does the first password change, so a second run changes nothing.
A move is frozen when it is first sent: key, target, reason, note and expected version. A retry sends the same payload. A reload of the parcel or an edit of the dialog makes a new key. The return path of the login never holds the search text.
Leave `edge/gateway/.env.example` alone and put the wanted line in the report. The legal text on cookies (`docs/legal/`) goes in the report too.
The coder deletes the two label tables of the template from its copy and does not edit `packages/web/template`.

Wrong above:

- RETRY RULE IS WRONG. The draft says that after a MoveParcels error as a whole the screen 'reloads, and keeps the keys for a retry'. contexts/logistics/logistics/internal/store/store.go:203-211 answers the stored result only when state, reason, note AND version (`past.Version == c.ExpectedVersion+1`) equal the first request. After a reload the version on screen is already +1, so the same request_key with the new expected_version gets MOVE_NOT_ALLOWED for a move that succeeded. Fix: freeze the whole request (key, to_state, reason, note, expected_version) when it is first sent and retry it unchanged. If the admin edits reason or note, or reloads the parcel, make a new key. Done-when 1 must test the whole payload, not only the key.
- units.yaml `specs: [shipping-app]` makes the gate red. tools/asdlc/repo_doctor.py:432-439 fails when openspec/specs/<spec>/ does not exist, and the draft only creates openspec/changes/shipping-app. repo_doctor runs in tools/ci/parts.py:136 ('drift'), so Done-when 4 (`parts.py repo` green) cannot hold. Fix: `specs: []`, as admin and logistics (units.yaml:333) have, and add the spec name in the archive commit.
- packages/web/session/src/cross-app.test.ts: the lines 39, 55 and 142 are wrong. The app lists are at line 34 (type of appMiddleware), 50 (`const apps`) and 132 (the loop). The title 'six distinct cookies ... three apps' is at 49 and the assertions per cookie follow at about 65 and 144.
- 'Take the session from createSessionServer instead of copying the gateway helpers of admin' does not cover the forced password change. packages/web/session/src/server.ts has no must-change flag: setSession does not write it and clearSession does not delete it. Admin keeps it in an extra cookie `<access>.mcp` (apps/admin/src/lib/gateway/session-cookie.ts:34, written and cleared in apps/admin/src/features/auth/actions.ts and changePasswordActions.ts, read in lib/gateway/session.ts). Also `requireAccess`, `guarded` and `attempt` redirect to /forbidden for an empty scope list, so the change-password page and action must use getToken/requireSession and never these helpers. The draft must name the cookie `shipping_session.mcp` and who sets, reads and clears it.
- contexts/logistics/logistics/internal/parcel/moves.go: the table of moves is lines 15-36, not 17-38. The two moves that need a reason are lines 17 and 26. The claim itself is right.
- Seed: 'one account in the group ... as staff_support.py does. A second run changes nothing' is not reachable as described. staff_support.create_member_through_gateway (e2e/tests/e2e/support/staff_support.py) makes a new random group and e-mail on each call. CreateStaff returns a one-time password only once, and the account is not usable before Login plus ChangePassword. The draft must give a fixed identifier, group name and local password, look up existing ones with ListStaffGroups/ListStaff first, and do the password change in the script.

Missing above:

- tools/seed/tests/test_seed_marketplace.py: runs seed-marketplace.sh against a fake gateway whose do_POST handles a fixed set of RPC names. It needs the StaffService calls and ChangePassword, and a test of the second run. Not in the write set.
- e2e/tests/e2e/step_definitions/test_shipping_app.py: a feature runs only through a binding file `test_*.py` with `scenarios(...)` (see test_staff_groups.py). The write set has only shipping_app_steps.py, so the new scenario would never be collected.
- e2e/unit/test_environment_settings.py:63-70 checks host_cookie and the session cookies per app. Add the shipping cookie if auth_flow.py gets a sign-in helper. tools/asdlc/tests/test_agora_env.py:205-210 and :229 assert the exported app addresses; add SHIPPING_BASE_URL (the draft names only line 286).
- edge/gateway/README.md:263: 'The root compose file sets TRUSTED_PROXIES=buyer,seller,admin (the three Next apps)' becomes false with this package. It is in no list of the draft.
- AGENTS.md:34 (diagram 'browser -> buyer, seller, admin') is missing from the AGENTS.md lines.
- README.md:21 (mermaid node 'buyer · seller · admin') is missing; the draft names only 72 and 104.
- docs/architecture/SECURITY_AND_RELIABILITY.md: besides line 71 and the cookie table (after line 79), the sentence below the table, 'The seller and admin cookies then also get the __Host- prefix', needs shipping.
- docs/legal/cau-hoi-dpo-phap-che.md:779-785 is the table of all cookies (admin_session, admin_refresh, admin_session.mcp), with a sentence on the __Host- prefix below it. The three shipping cookies need rows, or the report must say that the owner decides on the legal text.
- Specs that state a rule for the three apps by name and need a delta or a sentence that says why not: openspec/specs/frontend-session-client-context/spec.md:53 (X-Forwarded-For on every gateway call), openspec/specs/observability/spec.md:125 (one request id; access log without the query), openspec/specs/proto-single-source/spec.md:32 ('the three frontend apps'), openspec/specs/remaining-staff-access/spec.md:24 ('in the three apps'). The draft has a delta only for context-releases.
- Order id in a URL: `/parcels?search=<order id>` is not protected as admin paths are. packages/web/session/src/guest-guard.ts:10-12 and :23 drop the query only below /admin, and middleware.ts puts pathname plus query in x-pathname, so the order id goes into `/login?next=...`. The app must build its return path without `search`; the draft covers only the access log.
- Files to take from apps/admin that the copy list leaves out: `tailwind.config.test.ts` (fails when an adapter in use is left out by `withoutAdapters`) and `next.config.test.ts`. If tailwind.config.ts is copied with admin's list of left-out adapters, the shipping app needs the first test and its own list.
- tools/asdlc/tests/test_compose_lint.py:96 and :74 require exact text in the new image: `!contracts/admin-units` and `!apps/shipping` in Dockerfile.dockerignore, and `COPY contracts/admin-units ./contracts/admin-units` before `npm run build`. packages/web/scripts/app-settings.test.mjs needs rows of the README in the form `| `NAME` | build|runtime |` and no row OTEL_SERVICE_NAME. State these as acceptance points.

Shared files: the table in wave 3 of `plans/typed-codes/packages.md`.

## Agreed with the money design, for L3

- Migration in `contexts/ordering`: number 0009 or later; 0006 belongs to money step M2 and 0008 to goodwill refunds, and a number below an applied one is skipped.
- `UndoActor`: DELIVERY takes the value 7. The cancel path of M2 writes the undo in `updateStatusTx` (`store/order_status.go`) and takes the actor from the cancel reason, so each of the four parcel reasons needs its row there.
- Because the reason decides the actor, `CancelOrder` accepts only the reasons a buyer may give, by an allow list, so that a reason added later is refused. This lands with L1, before the branch is merged.
- M2 replaces `UpdateReturnStatus` by `DecideReturn` and deletes two values of `ReturnStatus`; the return screens and e2e helpers change there and not here.
