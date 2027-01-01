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

- Migration in `contexts/ordering`: number 0010 or later; 0006, 0008 and 0009 (`undo_answers`) belong to M2, M3 and M4, and a number below an applied one is skipped.
- `UndoActor`: DELIVERY takes the value 7. The cancel path of M2 writes the undo in `updateStatusTx` (`store/order_status.go`) and takes the actor from the cancel reason, so each of the four parcel reasons needs its row there.
- Because the reason decides the actor, `CancelOrder` accepts only the reasons a buyer may give, by an allow list, so that a reason added later is refused. This lands with L1, before the branch is merged.
- M2 replaces `UpdateReturnStatus` by `DecideReturn` and deletes two values of `ReturnStatus`; the return screens and e2e helpers change there and not here.

## Before M4: two packages that wait for nothing

**Files that the money steps M3 and M4 change** (its session, 2026-12-31; the M4 part comes from its plan, the final list follows). In `contexts/ordering/order/internal`: `app/app.go`; `events/{payment,undo,undo_progressed,return,return_changed,returns_closed,dispute,order_cancelled,publisher}.go`; `order/{cancel,cod_return,goodwill,lifecycle,order,return,voucher_settle,xu}.go`; `rpc/{errors,goodwill,order_money,return}.go`; `store/{undo,return,goodwill,cash_claim,cod_flag,order,order_status,order_money,lifecycle,returns_closed,seller_enforcement,user_erasure,xu_metrics,late_shipment}.go`; `store/fake/{order,return}.go`.

Free before M4: `events/order_shipped.go`, `order/shipment.go`, `rpc/shipment.go`, `store/shipment.go`, `store/fake/shipment.go`, a new file for `GetDeliveryDetails`, `contexts/logistics`, `apps/shipping`. Wiring in `app/app.go` and a new column in `store/order.go` wait for M4, and so does everything that cancels an order, because it goes through `decideUndo`.

Order migration: 0010 or later (M4 takes 0009). Name the file only when `main` is merged after M4.

### L3a. Logistics never loses a hand-over

May be merged at once, and must run before `order` fills the parcel fields.

**Goal.** A parcel appears for every order that was handed over, however long `logistics` or its database was down (ADR-0028: "the parcel appears later").

1. `contexts/logistics/logistics/internal/app/app.go`: the consumer of `OrderShipped` has the default retry budget of 5 minutes (`packages/go/pkg/consume/retry.go:15`) and then parks the event. It gets the budget of the erasure consumer beside it: errors that are not permanent are tried without end. Permanent refusals still go to `order.events.logistics.dlq`.
2. A counter of permanent refusals of that consumer and an alert `ParcelNotCreated`, in `infra/observability/prometheus/rules/alerts.yml` and its copy `infra/gitops/platform/monitoring/alerts.yaml`, with a section in `docs/runbooks/alerts.md` on how to read the dead letter and send it again.
3. README of logistics.

**Red first.** With a store that fails for longer than the old budget (a fake clock or a small budget, no waiting) the event is not parked and the parcel appears after the store is back; an event with half of its fields is still parked at once and counted. **Spec.** `logistics-parcels`. **Proof.** `make check UNIT=contexts/logistics/logistics`, `python3 infra/observability/check_dashboards.py`, `parts.py repo`.

### L3b. Delivery details and the parcel code

Built now on a branch of its own, merged after M4. It is lane D below with the contract parts that it needs, and the pure parts of lane H.

1. Contract: `GetDeliveryDetails` as in lane P point 1, with items (title, variant, quantity, no prices); audit action `order.delivery_view` (P3); refusal `ORDER_NOT_HANDED_OVER` (P4), audience none; gateway forwarder and gate (P9), with the entry in `repeatableReads` of `edge/gateway/internal/edge/write_once_test.go`.
2. Lane D, all points, with these changes:
   - **An address can be read only while the order is SHIPPED.** Before the hand-over and after the order ended the answer is `ORDER_NOT_HANDED_OVER`. So nobody with `shipment.view` can read the address of every buyer who ever ordered.
   - **An erased buyer is known by a fact and not by a text.** `EraseUser` removes `province_code` and `ward_code` from the stored address; the store reads `erased` from their absence together with the mask in the street, never from the name alone. A buyer who types the mask as a name still gets the parcel. A test covers both ways.
   - The handler reads the order through the existing service; new code only in new files. No edit of a held file.
3. Lane H, point 2, as a pure function with its tests: `order/parcelcode.go`, `CC`, 9 random digits, one Luhn digit. Not called yet.
4. Lane H, point 5, as a pure builder in `events/order_shipped.go` that takes the order row and the code, with the table as its test. Today's callers keep today's event until the hand-over lane switches them.

**Proof.** `make check UNIT=contexts/ordering/order` and `UNIT=edge/gateway`, `go test ./contracts/... ./packages/go/pkg/auditx/...`, `npm run check` in `apps/shipping` and `apps/admin`, `parts.py repo`.

## L3, L5 and L6: how they are built together

One integration branch from `main` after money step M4, one draft PR for L3, L5 and L6, then two small PRs that only delete (section "Removal"). L3 without L5 would cancel orders without telling anybody, so they are released together.

**Base of the line numbers.** `O/` = `contexts/ordering/order/internal/`. Files marked **[M]** are changed by M3 or will be by M4; their lines are those of `feat/one-decider` at `4412d2206`, all others those of `44ae89273`. Everything comes from reading code; nothing was run. M4 has no branch yet. **Before the start, read every [M] item again on `main`**, and check four things: the next free migration number, whether `payment` still books a CANCEL from SHIPPED without looking at the actor, what it does with `borne_by = AGORA` on a CANCEL, and whether `updateStatusTx` is still the only status write.

### Lanes

| Lane | Package | Writes | Starts after |
|---|---|---|---|
| **P** base | L3 | contract, migration, columns, pure moves, refusals, gateway, topics | M4 on `main` |
| **W** words | L5 | `packages/web/contract/src/views/**` | the contract commit of P |
| **H** hand-over | L3 | parcel code, `OrderShipped`, typed code refused | P |
| **F** order follows | L3 | delivered, cancel, stock, receipt, return, goodwill | P |
| **E** events in | L3 | consumer of `ParcelMoved`, wiring, reconciliation, saga view, alert | P; its real-store matrix after F |
| **D** delivery details | L3 | `GetDeliveryDetails` in `order`, block in `apps/shipping` | P |
| **T** seed and e2e | L3 | `tools/seed/**`, `e2e/**` | P; its scenarios run after all lanes are merged |
| **N** notices | L5 | `contexts/messaging/notification/**` | P |
| **B**, **S**, **A** | L3 and L5 | `apps/buyer/**`, `apps/seller/**`, `apps/admin/**`, one lane each | W |
| **L6** names | L6 | what is left after all lanes | all others |

Merge order: P, W, then H, F, D, N in any order, E, then B, S, A, T, then L6. One coder can take W after P.

### Owners of shared files

| File | Owner |
|---|---|
| `contracts/**`, generated code, `packages/go/pkg/auditx/catalogue.go`, `edge/gateway/**` | P |
| `contexts/ordering/migrations/**`, `O/store/order.go`, `O/rpc/errors.go`, `O/rpc/order.go` until the moves of P are merged | P; nobody edits `store/order.go` or `errors.go` afterwards |
| `O/rpc/order.go`, `O/rpc/shipment.go` after P | H |
| `O/store/order_status.go`, `O/store/fake/order.go`, `O/store/fake/return.go` | F |
| `O/app/app.go`, `O/config/config.go`, `contexts/ordering/order/.env.example` | E |
| `infra/compose/topics.txt`, `infra/gitops/platform/infra/redpanda.yaml` | P, for both new consumers |
| `infra/observability/**`, `infra/gitops/platform/monitoring/**`, `docs/runbooks/**` | E |
| `docs/architecture/**`, `plans/logistics/design.html`, `BACKLOG.md` | integrator, from the reports |
| one-line refusal rows in the three apps | P, so that the contract tests stay green; afterwards the lane of the app |
| `contexts/ordering/order/FEATURES.yaml`, `README.md` | the one exception to disjoint files: each lane edits only entries and sections of its own OpenSpec change, next to related ones, never at the end |

OpenSpec changes, one per lane so that deltas do not meet: `parcel-order-contract` (P), `parcel-hand-over` (H), `order-follows-parcel` (F and E; E adds only the requirement about the consumer), `delivery-details` (D), `parcel-notices` (N), `parcel-in-the-apps` (W, B, S, A; the integrator joins their parts), `no-carrier-names` (L6). T writes no spec; the lane whose scenario it proves names the e2e test. No two changes modify one requirement: the requirement named in a list below belongs to that lane only.

## L3. The order follows its parcel

The lane briefs in [lanes/](lanes/README.md) are newer than this section and win over it.

**Goal.** An order completes only after its parcel was delivered, and ends as cancelled with its money, xu, voucher and stock back when the parcel does not arrive. Nobody types a code.

**Fixed.** `order` is the only writer. `UndoActor` DELIVERY = 7. `CancelReason` 9 to 12, `Order.delivered_at` = 34 and `OrderShipped` 7 to 14 exist. Status stays SHIPPED after delivery. `order` never calls `logistics`.

**Two sentences of the plan that the code settles.** Section 6 says that the actor of a cancel is passed; "Agreed with the money design" says that it follows from the reason. The second is what the code does, so follow it. `design.html` draws `orders.parcel_version`; leave it out. Of all states `order` applies only DELIVERED, RETURNED, CANCELLED, LOST and DAMAGED, they are final (`contexts/logistics/logistics/internal/parcel/moves.go:15-36`), so an order gets at most one of them and the compare-and-set is enough.

### P. Base

1. **[M]** `contracts/platform/order/v1/order.proto`
   - `UNDO_ACTOR_DELIVERY = 7`.
   - `rpc GetDeliveryDetails(GetDeliveryDetailsRequest) returns (GetDeliveryDetailsResponse)` beside `GetShipmentTracking`. Request: `order_id`. Response: `recipient_name`, `phone`, `street`, `ward_name`, `province` (enum), `erased`, and `items` (title, variant name, quantity). Comment: staff with `shipment.view` only, audited first, never logged or cached.
   - Comments: `auto_complete_at` counts from `delivered_at`; `OrderShipped.goods_value` = `items_subtotal` minus the shop's own discount, before the platform voucher and xu; `carrier` is not filled any more; `UpdateOrderStatusRequest.tracking_number` and `CreateShipmentRequest.tracking_code` are refused when set; `CreateShipmentRequest.carrier` is ignored; `OrderCancelled.previous_status` can be SHIPPED. No real carrier name is left in a comment (lines 679, 689).
2. `contracts/platform/notification/v1/notification.proto`: codes 22 to 28 of lane N, `NotificationParams.parcel_reason = 16` and `cancel_reason = 17` (enums), the comment of `carrier_name`: not filled any more.
3. Audit action `order.delivery_view`, target `order`: `packages/go/pkg/auditx/catalogue.go` **[M]**, `contracts/testdata/audit-catalogue.json` **[M]** in the same order, the comment in `audit.proto:41-62` **[M]**, `apps/admin/src/features/admin/domain/auditCatalogue.ts` **[M]**, and the tests that count the actions.
4. Refusals in `O/rpc/errors.go` **[M]**, `contracts/testdata/refusal-reasons.json` **[M]** and the refusal tables of the apps in its `audience`:

   | Reason | Code | When | Audience |
   |---|---|---|---|
   | `TRACKING_CODE_NOT_ACCEPTED` | InvalidArgument | a caller sends a code | seller, admin |
   | `ORDER_NOT_DELIVERED` | FailedPrecondition | receipt or return before `delivered_at` | buyer |
   | `SHIP_FROM_UNKNOWN` | FailedPrecondition | no shop or province to make a parcel from | seller, admin |
   | `ORDER_NOT_HANDED_OVER` | FailedPrecondition | delivery details of an order without a parcel code | none |

   `TRACKING_CODE_TAKEN` goes with its rows (`errors.go:60`, json line 47, `apps/seller/src/features/order/refusals.ts:8`), its test (`reasons_test.go:223`) and `README.md:60`.
5. **Migration in `contexts/ordering/migrations/order`**, 0009 or the first free number above everything that M4 adds; a number below an applied one is skipped.
   - `orders.delivered_at TIMESTAMPTZ` NULL.
   - `order_undos_actor_check` again with `delivery`. **[M]**
   - Existing rows, before the index: `delivered_at = shipped_at` for status 3 and 4, because they will never get a parcel; `tracking_number = ''` for all, because typed codes lead nowhere and may be double.
   - `CREATE UNIQUE INDEX orders_tracking_number_key ON orders (tracking_number) WHERE tracking_number <> ''`. Not CONCURRENTLY: `sql_check.py` refuses it.
   - Down: undo rows with actor `delivery` become `system` before the old check returns.
6. **[M]** `O/store/order.go`: `Order.DeliveredAt`; `orderColumns` and `scanOrder` (306-324) get it at the same place. `toWireOrder` (`O/rpc/order.go:306-351`) fills it. The in-memory store keeps it.
7. `O/store/saga.go:35-49`: `ReservationStatusWrittenOff = 7`. The column has no CHECK.
8. **Pure moves, one commit, no behaviour change**, so that H and F do not meet:
   - `ShipOrder` and `writeShipped` out of `store/order_status.go` **[M]**, and `insertShipmentTx` out of `store/shipment.go`, into `store/handover.go`; `ShipOrder` of the fake **[M]** into `store/fake/handover.go`.
   - `UpdateOrderStatus` and `shipOrder` out of `order/order.go` **[M]** and `order/shipment.go` into `order/handover.go`; `ConfirmReceipt` of the service into `order/receipt.go`, of the handler (`rpc/order.go:204-231`) into `rpc/receipt.go`.
9. `edge/gateway/internal/edge/order.go` **[M]**: forwarder with `callRead`, pattern `PreviewCheckout`. `policy.go:30-102`: `GetDeliveryDetails` needs `staffperm.ShipmentView`. The test that pins the map and `rpc_classification_test.go` are red before. Until D is merged the call answers UNIMPLEMENTED.
10. Topics `logistics.events.order.dlq` and `logistics.events.notification.dlq` in `infra/compose/topics.txt` **[M]** and `redpanda.yaml` **[M]**: the topic loop with 7 days, the comment "no consumer yet", the allowed groups `order.logistics` and `notification.parcel`.

**Red first.** The contract test asks for value 7, the RPC and its fields; the migration test asks for the column, the check and the index, and runs up on rows with double codes, down and up again; the gateway tests of point 9.
**Spec.** `undo-contract`, `undo-record` (actor), `logistics-contract`, `edge-route-policy`, `audit-query-contract`.

### H. The hand-over makes the code

Files: `O/order/{handover,parcelcode}.go`, `O/order/shipment.go`, `O/rpc/{order,shipment}.go`, `O/store/{handover,shipment}.go`, `O/store/fake/{handover,shipment}.go`, `O/events/order_shipped.go` and their tests.

1. **One funnel.** `UpdateOrderStatus(SHIPPED)`, `CreateShipment`, the bulk action of the seller, seed and e2e all end in `shipOrder`. Code and event are made there and nowhere else.
2. **Code**, new `order/parcelcode.go`: `CC`, 9 digits from `crypto/rand`, one Luhn digit over them. Not a counter: it would show the number of orders to every seller.
3. **Collision.** Unique violation 23505 on `orders_tracking_number_key` or on the unique key of `shipments.tracking_code`, compared by exact constraint name: roll back and run the whole transaction again with a new code, at most 5 times, then an internal error. `ErrStatusConflict` is never repeated. The check `strings.Contains(ConstraintName, "tracking_code")` (`store/shipment.go:145`) goes.
4. **A typed code is refused** on both RPCs, for every target status, after the access check and before the audit call and any write. Only spaces count as empty. A carrier is ignored and not refused, because the old admin app always sends one.
5. **Event.** The builder gets the `store.Order` that the UPDATE returned; no extra read.

   | Field | From |
   |---|---|
   | tracking_code | the new code |
   | shop_id, from_province | `ShopID`, `ShipFromProvince`, else point 6 |
   | to_province | `ShippingAddress.Province` |
   | payment_method | `PaymentMethod`; COD for the old value 0 |
   | amount_to_collect | `TotalAmount` when the method is COD or 0 and `PaidAt` is nil, else 0 |
   | goods_value | `max(0, ItemsSubtotal - max(0, DiscountAmount - PlatformDiscountAmount))`: G - S of the money plan, section 7 rule 8, which is what Agora pays for a lost parcel from wave 3 on |
   | currency, promised_at | `Currency`, `EstimatedDeliveryAt` |
   | carrier | empty |

   The event id is seeded from the order id and not from the shipment id: an order ships once, and `shipments` goes.
6. **Shop or province missing.** Logistics sends such an event to its dead letters, and the order would stay SHIPPED for ever. When the stored value is empty, read the listing of the first item once, with the call that checkout uses (`order/flashprice.go:137-163`), before the transaction, and use its shop and province in the event. The order row is not changed. Still unknown, or no province of the buyer: `SHIP_FROM_UNKNOWN`, nothing is written. Listing down in this case only: UNAVAILABLE.
7. `shipments` still gets its row, with carrier `''` and the new code, so that `GetShipmentTracking` answers the old apps. **No checkpoint row and no sentence** (`order/shipment.go:45-50`). `defaultCarrier` and the `SPX` of `rpc/shipment.go:42-48` go; the audit metadata of `shipment.admin_create` loses `carrier`.
8. The log line keeps the order id and the code, and gets nothing about the address.

**Red first.**
- Every way of shipping gives `^CC[0-9]{10}$` with a right check digit, the same in the order, in `shipments` and in the event.
- A typed code is refused on both RPCs, for seller and staff, also on a move that is no ship, without an audit row.
- A forced collision ends with one order row, one shipment and one outbox row (real Postgres).
- COD collects `total_amount`; paid online and total 0 collect 0; vouchers of shop and platform together give the goods value of the table.
- The built event goes through the real `OrderConsumer` of logistics in a contract fixture: `order` writes the golden file, logistics reads it. No import across contexts.
- Missing province: read once from listing; still missing: refused and the order unchanged.

**Spec.** `order-lifecycle-guards` ("Shipment creation moves the order through the table", which says today that no number is ever invented), `order-admin-audit` ("Admin shipment creation is audited"), `order-service-runtime`, `shipping-origin` (one new requirement on the hand-over). The test names that these specs mention change in the same commit.

### F. The order after the hand-over

Files: `O/store/{order_status,undo,goodwill,return,lifecycle}.go`, `O/store/parcel.go` (new), `O/store/fake/{order,return}.go`, `O/order/{transitions,cancel,receipt,return,lifecycle}.go`, `O/order/parcel.go` (new), `O/rpc/{receipt,return}.go` and their tests.

1. **[M]** `store/order_status.go:100-101`: shipping sets no timer. The WHERE at 111-112 also refuses, under the row lock and so for every caller: COMPLETED without `delivered_at`; CANCELLED from SHIPPED with `delivered_at`. The same in `fake/order.go:233-300`.
2. `order/transitions.go:63-71`: SHIPPED to COMPLETED loses the seller; new row SHIPPED to CANCELLED only for the new `ActorDelivery`. `cancelFrom`, `systemCancelFrom` and `enforcementCancelFrom` are computed from the table and stay as they are, so buyer, `ForceFailSaga`, expiry and a ban still cannot cancel a SHIPPED order. A seller or staff who asks COMPLETED gets PERMISSION_DENIED. The dead branch in `UpdateOrderStatus` lies in a file of H: H deletes it, F reports when its table is merged. The value COMPLETED_BY_SELLER stays, old events hold it.
3. **Delivered**, `MarkDelivered(ctx, orderID, code, at)` in `store/parcel.go`: one UPDATE that sets `delivered_at = at` and, only while the status is SHIPPED, `auto_complete_at = at + AUTO_COMPLETE_AFTER`, for this id and code, status SHIPPED or COMPLETED, `delivered_at` NULL. `at` is `occurred_at` of the event. `paid_at` of a COD order stays NULL: undo, reconciliation and returns read it as "paid online".
4. **Cancelled by delivery**, `EndByParcel(ctx, orderID, code, reason)` in `order/parcel.go`: the existing cancel, not a second one.
   - **[M]** `order/cancel.go:58-65` `claimCancel`: the four parcel reasons use `AllowedFrom(CANCELLED, ActorDelivery)`.
   - **[M]** `store/order_status.go:197-207` `cancelActor`: four rows to DELIVERY. A test walks every value of `CancelReason`, because a value without a row silently becomes BUYER.
   - **[M]** `store/undo.go:41-45,98`: the ask carries the bearer; AGORA for LOST and DAMAGED, SELLER for the other two. M4 books the compensation of the seller for it.
   - After the commit all steps of `CancelOrderWithReason` run: stock, voucher, xu, flash units, with their sweeps. For LOST and DAMAGED `returnStock` is left out; flash units are a sale quota and come back in every case.
5. **Written off.** For LOST and DAMAGED `writeCancelled` sets the reservations of the order from COMMITTED or RELEASE_FAILED to WRITTEN_OFF **in the same transaction**; a second one would let the sweep release them first. The queries of `store/saga.go:386-437` skip the value by themselves; a test pins it.
6. **[M]** Receipt and return only after `delivered_at`. `ConfirmReceipt` answers `ORDER_NOT_DELIVERED`. `store/return.go:161-173` `checkReturnable` takes `delivered_at`, and `CreateReturnCapped` reads it in its `SELECT ... FOR UPDATE` (274-279); the check before the lock (`order/return.go:35`) and the fake change too. So no return is open when a parcel comes back.
7. **[M]** `store/goodwill.go:73-86`: an unpaid order can be refunded when it is delivered (SHIPPED or COMPLETED with `delivered_at`), as money plan section 8 says. An order paid online stays refundable while on the road; if its parcel then comes back, the cancel takes only what is left.
8. **[M]** `store/lifecycle.go:94-114` `ListAutoCompletable` also asks for `delivered_at`.

Unchanged on purpose, all start from COMPLETED: the return window, `OrderCompleted`, the COD platform share, the commit of a COD voucher, the sold count of COD, reviews, the first-purchase right of xu, referral.

**Red first.**
- A SHIPPED order 8 days after the hand-over stays SHIPPED; 7 days after delivery it completes.
- A refused COD parcel ends CANCELLED: xu, voucher and stock back, one undo with value and actor DELIVERY, channel NONE, no `OrderCompleted`.
- A paid order that comes back has one PROVIDER undo for the whole rest, also after a goodwill refund; both sum to what was paid.
- LOST: reservations WRITTEN_OFF, no `ReleaseStock` after two sweeps, bearer AGORA.
- Seller and staff cannot complete; receipt, return and COD goodwill are refused before delivery.
- Races on the real store: receipt against delivered, sweep against cancel, goodwill against cancel, return request against cancel.

**Spec.** `order-lifecycle-guards` ("Order status changes follow one transition table", "Cancelling claims the order first", "A cash-on-delivery order's vouchers are committed"), `order-receipt-completion` (receipt, auto-complete, return window, durations, completion actors), `order-lifecycle-contract`, and the spec of goodwill refunds that M3 creates **[M]**.

### E. The order hears the parcel

Files: `O/events/{parcel,consumers,order_cancelled}.go`, `O/config/config.go`, `O/app/app.go`, `O/app/{broker,helpers,wiring}_test.go`, `O/reconcile/stock.go`, `O/store/order_stock.go`, `O/order/sagaview.go`, the alert files.

1. New `events/parcel.go` for `platform.logistics.v1.ParcelMoved`; group `order.logistics`, topic `logistics.events`, dead letters `logistics.events.order.dlq`, all with defaults in `config.go`. Consumer options as `NewDisputeConsumer` (`events/consumers.go`): endless tries, one record at a time. **Not** the 25 s budget of the payment consumer, because nobody sends a `ParcelMoved` again. It needs only the two methods of F as an interface, so it is built beside F.
2. Rules, in this order: another type: acknowledge. Direction not TO_BUYER: acknowledge and touch nothing (wave 3 brings parcels to the shop). A state that is none of the five: acknowledge, an unknown one with a warning. Order unknown, or code not the one of the order: permanent. Never compare buyer or seller id: they are hashes after an erasure.
3. DELIVERED calls `MarkDelivered`; RETURNED, CANCELLED, LOST, DAMAGED call `EndByParcel` with PARCEL_RETURNED, PICKUP_FAILED, PARCEL_LOST, PARCEL_DAMAGED. The reason follows from the state, because `ParcelReason` is free on a cancel.

   | Order | DELIVERED | one of the other four |
   |---|---|---|
   | SHIPPED, not delivered | set | cancel |
   | SHIPPED, delivered | nothing | permanent |
   | COMPLETED | set `delivered_at` when it is missing | permanent |
   | CANCELLED | permanent | same reason: nothing; another: permanent |
   | PENDING, PAID | permanent | permanent |

   A lost compare-and-set reads the order again and decides by this table. The payment consumer acknowledges every conflict; do not copy that.
4. Idempotent by the compare-and-set, the id `cancel:<order_id>` and the fixed event ids. `dedupe` before and after, as in `events/dispute.go`. A crash after the commit is finished by the sweeps.
5. A permanent refusal logs an error with the order id and counts `marketplace_order_parcel_events_refused_total`; alert `ParcelEventRefused` in `infra/observability/prometheus/rules/alerts.yml` and its copy in `infra/gitops/platform/monitoring/alerts.yaml`, with a section in `docs/runbooks/alerts.md` **[M]** on how to read the dead letter and send it again. No alert on dead letters exists today, and such an order would hang without a sign: its parcel is final, so it is not under Sự cố.
6. `events/order_cancelled.go:34-45` **[M]**: `previous_status` is SHIPPED when `ShippedAt` is set.
7. `reconcile/stock.go:109-116`: `OrderReservation` (`store/order_stock.go:12-21`, read by position) gets the reservation status. WRITTEN_OFF expects COMMITTED with the same quantity in listing, and RELEASED is the difference. Without this every lost parcel is reported each night.
8. `order/sagaview.go:87,112-135`: WRITTEN_OFF counts as ended, else staff and buyer read "pending retry" for ever. A delivered COD order reads as collected.

**Red first.** The table of point 3: five order states and eleven parcel states, each event twice, first with a fake, then on the real store after F; a TO_SHOP parcel changes nothing; a down database is tried again and nothing goes to the dead letters; reconciliation is clean after LOST and red when listing released the stock; the service reads a `ParcelMoved` from a real broker (`broker_test.go`).
**Spec.** `order-follows-parcel`: new requirement on the consumer; `stock-reconciliation`; `order-read-access` ("The saga view reflects persisted state").

### D. Name, phone and street for the shipping app

Files: `O/rpc/delivery_details.go`, `O/order/delivery_details.go`, `O/store/delivery_details.go` (all new), `apps/shipping/**`.

1. The handler takes a user with `shipment.view` and nobody else: `requireStaff` as in `contexts/logistics/logistics/internal/rpc/handler.go:57-62`. Buyer, seller, `order.view` and a service are refused. Do not use `accessTo` with owner ids.
2. Order: read, NOT_FOUND; no parcel code: `ORDER_NOT_HANDED_OVER`; audit `order.delivery_view` through `h.gate.Do` with the order id only; then build the answer. Audit down: UNAVAILABLE and no address. No path without an audit row, and the response is never logged.
3. The service finds its store as `UserObligations` does (type assertion on `orderRepo`, `order/order.go`), so `app.go` is not touched. It reads `order_db` only: the address is a copy in `orders.shipping_address`.
4. Erased buyer: `EraseUser` (`store/user_erasure.go:33-71` **[M]**, read only) writes a mask. The store recognises it by its own constant `erasedMask` and answers `erased = true` with empty fields; the app writes the words.
5. `apps/shipping`: `order: OrderService` in `src/lib/clients.ts`; a section "Người nhận" and "Hàng trong kiện" in `ParcelDetailView.tsx`, loaded on its own, so that a failure of `order` or `audit` shows "Chưa tải được địa chỉ" and the parcel and its moves still work. No cache. The list never calls it: each call writes an audit row.

**Red first.** Every principal of point 1; audit down gives no address; an erased buyer; an order that was not handed over; the parcel page with this call failing.
**Spec.** `order-staff-access` ("Staff changes and opened orders are audited first"), `shipping-app` ("The four screens").

### T. Seed and e2e

1. New `e2e/tests/e2e/support/parcel_support.py`: a staff account with `shipment.view` and `shipment.edit`, made once per run through `staff_support`; find the parcel by order id with `ListParcels`; move along `allowed_moves`, never along a fixed route, because PICKED_UP goes straight out only within one province; poll `delivered_at` or the status of the order. Several orders move with `MoveParcels` and are waited for once.
2. Helpers that complete as the seller become: ship as the seller, deliver, `ConfirmReceipt` as the buyer. `oic_order_support.py:266-290`, `order_lifecycle_support.py:44`, `plp_support.py:221` **[M]**, `prm_rma_support.py:39` **[M]**, `review_order_support.py:70`, `d2_support.py:164`, `flows/order_flow.py:58-96`. Two of them need the buyer as a new parameter. `create_shipment_via_api` has no caller: delete it.
3. A step that needs only "shipped" stops there. A step that opens a return needs "delivered": `order/{return_refund_settlement,dispute_refund,cash_refund,cod_refund_claims,direct_refund}`, `seller/return_refund_ui`, `frontend/dispute_cases_ui`, `admin/{customer_care_team,order_team}`, `engagement/dispute_escalation`, `analytics/net_order_facts`, `payment/xu_refunds`. Read this list again after M4 **[M]**.
4. Scenarios whose text becomes false: `notification/order_work.feature` "A shipment without a tracking code reaches the buyer feed once"; `frontend/seller_bulk_ship.feature`, which types `T1`; the audit check of `order_team_steps.py:101`.
5. New scenarios: (a) an admin delivers a parcel, the buyer sees "Đã giao" and the order completes by the timer; (b) three failed COD attempts, returned, order cancelled, stock back; (c) a seller cannot complete. They need `services: [order, logistics]` in `FEATURES.yaml`.
6. **Windows.** `AUTO_COMPLETE_AFTER` is 12 s in dev, staging and compose and now counts from delivery. A scenario that clicks "Đã nhận được hàng" opens the page first and delivers afterwards. An open return stops the timer. The values stay.
7. `tools/seed/seed_full_marketplace.py:1498-1503,1580-1603`: same path, with the shipping account of `seed-marketplace.sh:118` and `MoveParcels`. It checks every answer: today it ignores them, so it would report completed orders and make no review. The `SPX-VN-` codes go.
8. `e2e/compose/README.md:17` **[M]**: "after delivery".

### Done when

1. Every red-first line above is quoted in a report.
2. `make proto`, then `make check UNIT=contexts/ordering/order`, `UNIT=contexts/messaging/notification`, `UNIT=contexts/logistics/logistics` and `UNIT=edge/gateway` with stores, nothing skipped; `go test ./contracts/... ./packages/go/pkg/auditx/...`.
3. `e2e/.venv/bin/python -m pytest tools/asdlc/tests tools/seed/tests infra/gitops/tests` and `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo` are green.
4. `git grep -n "COMPLETED_BY_SELLER"` finds only the contract, generated code and readers of old events.
5. The integrator runs the new scenarios and those of T3 and T4 on a feature environment, later on dev.

**Lens for the review.** A second way to cancel or to complete; a timer that starts without delivery; a parcel reason that is recorded as the buyer's; stock released for a lost parcel; an address in a log, an event or an audit row; an order that can hang without an alert; a check outside the row lock.

### Release and rollback of L3 and L5

- The automatic order fits: `platform` (topics), `audit` (it refuses an unknown action), the other contexts, `edge`, the apps. No new required setting.
- **Between `order` and the apps, some minutes.** Old seller app: a hand-over without a code works, one with a code is refused with a reason that it does not know. Old admin app: works, its carrier is ignored. "Hoàn thành" of seller and admin is refused. The old buyer app still offers receipt and return, and the server refuses them.
- **`ordering` back by one version.** The schema stays. Orders that L3 shipped have no timer or one from delivery, so the old sweep completes nothing too early. Events wait in Kafka and are read after rolling forward. The old version again starts a timer at the hand-over, lets the seller complete and sends `OrderShipped` without parcel fields. Those orders never get a parcel; after rolling forward they stay SHIPPED until the statement of the migration (`delivered_at = shipped_at`) is run for them by hand. A parcel that comes back for an order completed in that time goes to the dead letters and the alert, and staff refund it. The old nightly check reports written-off stock; that is only noise. Accepted, because there is no real data; the runbook gets the statement.
- **`messaging` back by one version:** notices of parcels come late, after rolling forward. **An app back by one version:** notices with a new code read "unknown", nothing breaks. **`logistics` back:** nothing changes, it already makes parcels from these fields.

## L5. Buyer and seller see the parcel

The lane briefs in [lanes/](lanes/README.md) are newer than this section and win over it.

**Goal.** Buyer and seller read where the parcel is, are told when it moves or the order ends, and no screen says "paid" or "delivered" before it is true. Existing components only.

### W. Words and shared views: `packages/web/contract/src/views`

1. **[M]** `orders.ts`: `deliveredAt` in `ViewOrder` (30-69) and `mapOrder` (118-154) with `isoTs`, empty when unset, as `shippedAt`; the fixtures of the three apps that no longer compile get the field in this lane, one line each. One function `orderStateText(order)`: "Đã giao" for a SHIPPED order with `deliveredAt`, else `ORDER_STATUS_TEXT`.
2. `parcels.ts`: `mapTracking` from `GetTrackingResponse` to a view with codes and times, no words inside; used by buyer and seller. `parcels.test.ts` covers it.
3. New `cancelReasons.ts`: `Record<CancelReason, string>` for the buyer and for the seller, so that a reason without words does not compile. The sentence that stock went back to the shop is true only for some reasons, so it is part of the table and no default. The sentence about money appears only when the order was paid or used xu.
4. `labels/{types,vi,en}.ts` and `notifications.ts`: title and body of codes 4 and 22 to 28; `trackingCode`, `parcelReason`, `cancelReason` in `ViewNoticeParams`; ORDER_SHIPPED_BUYER leaves `MoneyNoticeCode`. "Chuồn Chuồn" comes from `SHIPPING_BRAND`. A cancel without money has no amount: its text without the money sentence is chosen by code, because a missing placeholder reads as unknown. `labels.test.ts:100` changes.

### N. Notices: `contexts/messaging/notification`

1. New consumer `internal/events/parcel.go` of `ParcelMoved`: group `notification.parcel`, dead letters `logistics.events.notification.dlq`; config, app wiring, README, `.env.example`. Only direction TO_BUYER. Duplicate mark and rows in one transaction through `apply`; the switches of the user count.
2. Codes and parameters, never a sentence (typed codes, rule 3):

   | Code | From | Reader |
   |---|---|---|
   | 22 PARCEL_OUT_FOR_DELIVERY_BUYER | `ParcelMoved` OUT_FOR_DELIVERY | buyer |
   | 23 PARCEL_DELIVERED_BUYER | DELIVERED | buyer |
   | 24 PARCEL_DELIVERY_FAILED_BUYER, with the reason | DELIVERY_FAILED | buyer |
   | 25 PARCEL_RETURNING_BUYER | RETURNING | buyer |
   | 26 PARCEL_RETURNING_SELLER | RETURNING | seller |
   | 27 ORDER_ENDED_BY_DELIVERY_BUYER, with the cancel reason, money and xu | `UndoDecided` | buyer |
   | 28 ORDER_ENDED_BY_DELIVERY_SELLER, with the cancel reason | `UndoDecided` | seller |

   RETURNED, CANCELLED, LOST and DAMAGED give no parcel notice, because the cancel already tells it.
3. **[M]** `internal/events/order.go`: `undoNotices` sends 27 and 28 for the four parcel reasons; today `cancelText` answers nothing and nobody is told. `OrderShipped` becomes code 4 with the order id and the parcel code, without a carrier. Money step M5 rewrites the other order notices and keeps these codes.

**Red first.** One table over all parcel states and both directions; a repeated event gives one notice; a cancel for each of the four reasons, paid, COD and with xu, reaches both people; no stored row has a title or a body.

### B. Buyer: `apps/buyer`

1. `src/lib/gateway/client.ts:35-50`: `LogisticsService`. `orders-tracking.ts:40-51` calls `GetTracking` by order id. NOT_FOUND = "Đang chờ tạo kiện"; every other error = "Chưa tải được hành trình". Today both become null.
2. `OrderTimeline.tsx:39-49,85-150` and `OrderTimelineSection.tsx`: steps from the parcel; the saga steps stay for an order without one. The carrier in the header is `SHIPPING_BRAND`.
3. **[M]** Receipt and return only with `deliveredAt`: `OrderDetailView.tsx:268`, `OrderList.tsx:158-160`, `domain/lifecycle.ts:41-46`.
4. `domain/orderDetail.ts:15-49`: `orderSteps` takes the order. "Đã thanh toán" is done only with `paidAt`; for COD it stands after delivery. "Đã giao" comes from `deliveredAt`. `cancelNote` (65-85) uses the table of W. `cancelReasons.ts:14-29` does not change: a buyer never picks a parcel reason.
5. `src/components/shell/ConsumerShell.tsx:431-445`: the footer names only `SHIPPING_BRAND`.

### S. Seller: `apps/seller`

1. **L3 part.** `ShipOrderButton.tsx:33,44,79-98` and `BulkShipModal.tsx:30,40-65,111-122` lose the code fields; the bulk dialog lists the chosen orders. `features/order/actions.ts:23-85` and `lib/gateway/orders.ts:90-102` lose the parameter, and the action asks only for SHIPPED, not for any status. `features/seller/domain/bulkShip.ts:55-56` goes. Button "Giao cho Chuồn Chuồn"; the toast shows the code of the answer.
2. **[M]** `OrderDetailView.tsx:150-185` and `app/seller/orders/[id]/page.tsx:41`: the tab "Vận chuyển" reads `GetTracking`, only when it is open. The print pages (`orders/print/page.tsx`) make no call to `logistics`; the slip stays until wave 2 and prints the code of the order.
3. `domain/fulfilment.ts:5-24` takes the order, same rules as buyer point 4. The cancel alert uses the table of W.

### A. Admin: `apps/admin`

1. **L3 part.** `OrderControls.tsx:19-88`: one button without fields; carriers and "Đánh dấu hoàn thành" go. `features/orders/actions.ts:78-107` and `lib/gateway/orders.ts:249-265` **[M]**: hand-over through `UpdateOrderStatus(SHIPPED)`, so no app calls `CreateShipment`. `domain/orderRules.ts:20-28` **[M]** loses `complete`.
2. **[M]** `OrderDetailView.tsx:175-184` and `page.tsx:67-82`: parcel code and "Đã giao lúc" from the order; `getOrderShipment` goes. Staff with `order.view` have no right to `GetTracking`, so the page does not call it.

### Tests, specs, done when

- **Red first, components:** receipt and return hidden before `deliveredAt`; a COD order on the road is not "Đã thanh toán"; the timeline when loaded, without a parcel and when unavailable; LOST does not say that stock went back; no input for a code in any dialog; one click ships once.
- **Spec.** `ui-orders` (rows, only real data, detail anatomy, timeline), `order-lifecycle-ui` (receipt, return window), `ui-seller` ("The seller order detail is an Advanced Profile"), `seller-bulk-ship` (bulk ship, action, verification), `order-staff-access` ("The order team works in the admin app"), `buyer-notifications` ("Shipping an order notifies the buyer"), a new requirement for parcels and for a cancel by delivery in `notification-order-work`.
- **Commands.** `npm run check` in `packages/web`, `apps/buyer`, `apps/seller`, `apps/admin` and `apps/shipping`; `npm run build -w <app>` for each through `tools/devenv/buildlock.sh`; `make check UNIT=contexts/messaging/notification`. `git grep -nE "getShipmentTracking|createShipment" -- apps` finds nothing.
- **Lens for the review.** An outage shown as "nothing there"; a date or a paid mark that the order does not have; two notices for one fact; a sentence written by a service.

## L6. No real carrier names

**Goal.** No tracked file names a real carrier, and a test keeps it so. One coder, after all lanes are merged. The lanes above already clean the files they write.

1. **Left after the lanes, look again:** order tests in `O/{app,events,order,rpc,store}` that still use such a name as a value; `analytics/internal/events/order_test.go:121` **[M]**; `notification/internal/store/notice_code_pg_test.go:30`; `edge/gateway/internal/edge/collector_checkout_values_test.go:14`; `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx:181`; `apps/buyer/src/features/listing/domain/fabricatedText.ts:17`, whose entry goes because the new test covers it; `AGENTS.md:50`; `contexts/ordering/order/README.md:43`; `contexts/ordering/order/FEATURES.yaml`; `edge/gateway/FEATURES.yaml:5368`; specs `advertised-price-ui:10,34`, `edge-tracking-collector:160`.
2. A test value becomes "Chuồn Chuồn" where a name is meant and a neutral word where any text will do. No assertion gets weaker.
3. **The refusing test**, `tools/asdlc/tests/test_no_carrier_names.py`: walks `git ls-files`; whole words, case-sensitive: `SPX`, `GHN`, `GHTK`, `Viettel Post`, `VNPost`, `J&T`, `Ninja Van`, `Giao Hàng Nhanh`, `Giao Hàng Tiết Kiệm`. "Giao hàng nhanh" in a sentence is ordinary Vietnamese and passes. Exempt: `openspec/changes/archive/**`, `plans/**`, lock files, binary files, the test itself. Its message names file and line. The `tools` part of the CI runs it.
4. Red first: the test on the tree before point 1. A second test feeds it a sample with each name and with the ordinary sentence.

**Spec.** `no-carrier-names`: one requirement in `shipping-app`, plus the deltas of the two specs above.
**Done when.** `e2e/.venv/bin/python -m pytest tools/asdlc/tests/test_no_carrier_names.py` and `tools/ci/parts.py repo` are green, and the tests of every touched package.
**Release.** Only words and tests; nothing to roll back.

## Removal: two PRs after L3, L5 and L6 run in dev

**R1, code and contract.** Done on 2027-01-01 (`plans/typed-codes/run/wave-5.md`). After a search finds no caller in `apps`, `edge/gateway`, `e2e` and `tools`.
1. `order.proto` **[M]**: `CreateShipment`, `GetShipmentTracking`, `Shipment`, `ShipmentCheckpoint`, `ShipmentStatus` and their requests; `OrderShipped.carrier = 4` and `UpdateOrderStatusRequest.tracking_number = 3`, number and name reserved; `NotificationParams.carrier_name = 6` the same way. `contracts/buf.yaml` **[M]** has the exceptions for RPC, message, field and enum value of `order.proto`; `ENUM_NO_DELETE` needs one for this PR.
2. The three carrier entries of `contracts/fixed_sets_contract_test.go:45,50,51` **[M]**, and the RPC lists of `lifecycle_compat_test.go:465`, `trust_legal_compat_test.go:267-268`, `q7_contract_compat_test.go:1029-1030` **[M]**.
3. Gateway: `order.go:351-380` and the tests that name the calls.
4. `order`: `order/shipment.go`, `rpc/shipment.go`, `store/shipment.go`, `store/fake/shipment.go`, the insert in `store/handover.go`, the wiring in `app.go`, their tests. The audit action `shipment.admin_create` stays in the catalogue, because old rows carry it.
5. Specs `order-read-access` ("Shipment tracking is readable only by the order's parties"), `order-admin-audit`, `order-lifecycle-guards`; README, `CONTEXT_MAP.md`, `docs/frontend/agents/catalog.json`.

**R2, tables.** R2 done on 2027-01-01 (`drop-shipment-tables`): migration `0012_drop_shipments` drops `shipment_checkpoints` and `shipments`, and its down file creates them again, empty, for a rollback to the version before R1.

**Done when.** `git grep -nE "CreateShipment|GetShipmentTracking|shipment_checkpoints"` finds only migrations, archives and plans; `buf breaking` is green with the one exception, which R2 removes; `make check UNIT=contexts/ordering/order`.
**Rollback.** R1 back by one: orders handed over in between have no `shipments` row, and no app reads it. R2 back by one: R1 does not use the tables.

## L3, L5 and L6: decisions and corrections

They win over the text above. Two readers checked the draft, one against the code and one as a design. The line numbers are read again after M4.

**Decisions.**

- Migration of `ordering`: 0010 or later, named after M4 is on `main`.
- Orders from before L3: the migration marks them as delivered at their hand-over and clears typed codes, with `WHERE tracking_number <> ''`.
- **The release window and a rollback are repaired by one tested script**, not by the statement of the migration: only orders of status 3 or 4 without `delivered_at` whose code does not match `^CC[0-9]{10}$`; it also sets `auto_complete_at` when that is empty. It runs once after the old pods are gone and again after a rollback was rolled forward. A test proves that an order on the road stays untouched.
- `logistics` with L3a is healthy before `order` with L3 is released.
- **One bad order must not stop the others.** In the consumer of `ParcelMoved` errors of the calculation and database errors of the classes 22 and 23 are permanent; only outages are tried without end. An alert watches the age of the oldest event that is not applied. Test: a poison order, then a good one.
- **A comparison between the two services is built in wave 1:** the existing reconciliation counts SHIPPED orders without `delivered_at` that are older than 14 days, with an alert. It finds every kind of hanging order.
- **A way out for staff:** `ForceFailSaga` may cancel a SHIPPED order that hangs, when its parcel is final or does not exist. It keeps its permission `order.force_cancel`, its audit row first and the actor STAFF. The runbook names it.
- `SHIP_FROM_UNKNOWN`: `order` reads the listing with its own service principal and not with that of the caller. NOT_FOUND counts as unknown. Checkout refuses a cart whose shop or province is not known, so new orders cannot reach this state; the text tells the seller to contact Agora.
- A cancel by delivery closes the open claims of the order in the same transaction, under the order lock and **before** `decideUndo`, or their reservations are still counted. They get `RETURN_STATUS_CLOSED = 7` and one `ReturnChanged` each, never REJECTED, which would let the buyer dispute and count against the seller. `RefundReturn`, the sweeps and `RuleReturn` refuse a CANCELLED order. A dispute that is open on such a claim still needs its design: a ruling finds nothing left and is parked.
- The timer after delivery starts from the later of `occurred_at` and now, so a late event still leaves the buyer the full time.
- The bearer of a lost or damaged parcel is AGORA. Agreed with the money session on 2026-12-31 for M4: the compensation of the seller (G - S - C, for COD G - S) is booked from the start and not only in wave 3, a delivery cancel is never refused because of its bearer, and the seller's money of a CANCELLED order is released when its undo is BOOKED and no other undo is open. A contract test pins it.
- The platform voucher of a checkout over several shops comes back only when all its orders are cancelled, as today. A test has a sibling that was delivered.
- Staff with only `order.view` see code and time of delivery, no timeline. The return window and reviews keep starting at COMPLETED.
- L6 removes names of carriers. The boundary of the refusing test is "no letter before or after", so that `SPX_STANDARD` and `SPX123` are found.

**Corrections of the text above.**

- S1 names the wrong lines. apps/seller/src/features/seller/domain/bulkShip.ts:55-56 are `case Code.Unavailable` / `case Code.DeadlineExceeded` ("Dịch vụ đơn hàng đang bận"). The tracking text is `case Code.AlreadyExists` at 53-54. A coder who deletes 55-56 removes the outage message and keeps the dead one.
- H6 is wrong for staff. It says to read the listing "with the call that checkout uses (order/flashprice.go:137-163)". That call forwards the caller's principal (contexts/ordering/order/internal/upstream/domain.go:137-142 uses the service principal only when there is no user). listing `canSee` (contexts/catalog/listing/internal/rpc/listing.go:422-441) hides a non-published listing from everyone but its owner, moderation.view and services. So a staff member with order.edit who hands over an order whose listing was since taken down gets NOT_FOUND, and the hand-over is refused with SHIP_FROM_UNKNOWN although listing knows the shop. The read must always use the order service principal (listingReadScope). The draft must also say what NOT_FOUND means here.
- P cannot be merged green alone, and the order "P, then W" hides it. packages/web/contract/src/views/labels/types.ts:75,111-112 makes notificationTitle and notificationBody a `Record<Exclude<keyof typeof NotificationCode, MoneyNoticeCode>, string>`. As soon as P adds codes 22 to 28 to notification.proto and regenerates, vi.ts and en.ts no longer compile, so `npm run check` in packages/web fails until W lands. The draft gives P only the refusal rows. Either W's label entries go into P's contract commit, or P and W merge together.
- P9 misses a test that goes red. A forwarder with `callRead` needs an entry "platform.order.v1.OrderService/GetDeliveryDetails" in `repeatableReads` of edge/gateway/internal/edge/write_once_test.go (list around lines 95-107). TestOnlyRepeatableReadsAreRetriedOnUnavailable counts 3 upstream calls and expects 1 for an unlisted RPC. P9 names only the policy map test and rpc_classification_test.go.
- P5 as worded is refused by the repo's own check: "`tracking_number = ''` for all". tools/asdlc/sql_check.py (`writes_every_row`) rejects an UPDATE without WHERE. It must be `... WHERE tracking_number <> ''`. The draft cites sql_check only for CONCURRENTLY.
- The rollback section of `ordering` misses an effect of the new unique index. The old version still accepts typed codes, and it runs `UPDATE orders SET tracking_number` (store/order_status.go:94-126) before it inserts into `shipments`. A duplicate typed code then fails on orders_tracking_number_key in the UPDATE, which is wrapped as "update order status: ...", so the caller gets Internal and not ALREADY_EXISTS / TRACKING_CODE_TAKEN (only insertShipmentTx, store/shipment.go:145, maps 23505). The same holds for an old pod during the rollout. The text says the schema simply "stays".
- T6 is false: "An open return stops the timer." store/lifecycle.go:97-98 blocks on PENDING, and on APPROVED only when `orders.paid_at IS NOT NULL`. An APPROVED return of a COD order does not stop it, nor does a REJECTED one. dde_support.py `order_with_return` (COD, rejected or approved) says so itself and relies on the 20 s return window after the 12 s timer. With 12 s counted from delivery the COD scenarios must be planned for a COMPLETED order.
- T6 describes a scenario that does not exist, with a method that cannot work. No e2e file clicks "Đã nhận được hàng"; receipt is only called by RPC (cod_sales_count_steps.py:96, fulfilment_integrity_steps.py:39, referral_reward_steps.py:49). "Opens the page first and delivers afterwards" fails, because B3 draws the button only with `deliveredAt` and the page is server-rendered: it needs a reload after the delivery.
- T2 lists order_lifecycle_support.py:44 and prm_rma_support.py:39 among "helpers that complete as the seller". Both only ship (`ol.ship`, `ship_if_paid`). What must change is their callers that then confirm receipt or open a return. If `ol.ship` itself starts to deliver, order/banned_seller_orders (test_order_banned_seller_orders.py:47-48 waits for SHIPPED) and other "shipped" steps change meaning.
- Release section: '"Hoàn thành" of seller and admin is refused'. The seller app has no such action. updateOrderStatusAction has one caller, ShipOrderButton.tsx:41, and it sends SHIPPED. Only apps/admin/src/features/orders/OrderControls.tsx:79-88 completes orders.
- L6 point 3: whole words do not cover names that the tree really holds. `_` and digits are word characters, so `\bSPX\b` does not match `SPX_STANDARD` (edge/gateway/internal/edge/collector_checkout_values_test.go:14, edge/gateway/FEATURES.yaml:5368, edge-tracking-collector spec:160, all in point 1's own list), `SPX_VN_` (e2e/tests/e2e/flows/order_flow.py:70) or `SPX123` (ShipOrderButton.test.tsx:84). The refusing test would be green with them present, so "a test keeps it so" does not hold. Define the boundary as "no letter before or after".
- The stated base of the line numbers is not kept. For files marked [M] the draft promises lines of feat/one-decider, but many are those of main. On feat/one-decider: TRACKING_CODE_TAKEN is errors.go:69 (draft 60) and refusal-reasons.json:52 (draft 47); apps/admin/src/lib/gateway/orders.ts createShipment and completeOrder are 255-271 (draft 249-265); orderRules.ts orderMoves is 23-31 (draft 20-28); admin OrderDetailView.tsx shipment block is 187-196 (draft 175-184); views/orders.ts ViewOrder is 31-70 and mapOrder 100-156 (draft 30-69 and 118-154; main has 30 and 99); order.proto carrier comments are 716 and 726 (draft 679 and 689); lifecycle_compat_test.go is 460 (draft 465); gateway CreateShipment starts at 367 (draft 351).
- The base commit is already stale. feat/one-decider is at 9ffaafc08, three commits after 4412d2206. They touch buyer files of lane B: OrderDetailView.tsx, OrderList.tsx, OrderActionButtons.tsx, ReturnRequestSection.tsx, domain/returnLimit.ts.
- `files_changed_by_money` is incomplete, although the package text marks some of these as [M]. Missing from M3: apps/buyer/src/features/order/OrderDetailView.tsx, OrderList.tsx, domain/returnLimit.ts and ReturnRequestModal.tsx; contexts/ordering/order/internal/rpc/goodwill.go and order_money.go; store/order_money.go, cash_claim.go, cod_return.go and cod_flag.go; events/undo.go, undo_progressed.go, return_changed.go and payment.go; order/goodwill.go, flashprice.go, xu.go and voucher_settle.go; contracts/event_types_contract_test.go; e2e/src/pages/admin_payments_page.py. flashprice.go matters because H reads the listing through the same path.
- T7: seed_full_marketplace.py is told to use "the shipping account of seed-marketplace.sh:118". Line 118 is in the middle of the group lookup; the account is defined at 36-37 and made by seed_shipping_admin (72-137). Nothing makes seed_full_marketplace.py run after that script and no caller chains them, so on a fresh environment the account may not exist. The draft must say which script makes it, or let seed_full make its own.
- E2e scenarios that break and are not named in T3: order/cod_sales_count.feature, order/fulfilment_integrity.feature and referral/referral_reward.feature. Each ships and then calls ConfirmReceipt at once in its own step file (cod_sales_count_steps.py:96, fulfilment_integrity_steps.py:39, referral_reward_steps.py:49), not through a helper of T2, so each gets ORDER_NOT_DELIVERED. All three need a delivery step.
- E2e scenario that breaks through the new seller texts: seller/seller_cockpit.feature. Lane S renames the button to "Giao cho Chuồn Chuồn" and the toast shows the code, but e2e/src/pages/seller_order_detail_page.py:30,42,46 look for "Bàn giao vận chuyển" (exact), "Xác nhận bàn giao" and the exact toast "Đã bàn giao vận chuyển". Other page objects to check: seller_orders_page.py:46 ("Xác nhận gửi"), seller_bulk_ship_page.py (`tracking_inputs`), admin_orders_page.py:11 ("Bàn giao vận chuyển", used by admin/order_team.feature), order_detail_page.py:54.
- FEATURES.yaml `services` of existing scenarios. T5 asks for `services: [order, logistics]` only on the three new ones. Every scenario that now needs a delivery (completed orders, returns, reviews, payouts, xu, referral, cod share, goodwill refund) depends on logistics, and release_e2e.py selects and excludes by `services` (docs/asdlc/release.md, "Which scenarios"). Without it a release of logistics does not run them.
- M3's order/goodwill_refund.feature completes a cash order with p.ship_and_complete (test_goodwill_refund.py:36), so it also needs the new buyer parameter, as does payout_hold_steps.py:46. It is a further caller to name in T.
- Lane A misses `takesGoodwillRefund` (apps/admin/src/features/orders/domain/orderRules.ts:33-39 on feat/one-decider). F7 lets the server refund a delivered COD order that is still SHIPPED, but the admin page offers the form only for COMPLETED or with `paidAt`. It needs `deliveredAt` and a test, otherwise F7 has no way in for staff.
- W's `orderStateText` has no named caller. The badges read `order.statusText`: buyer OrderDetailView.tsx:212-216 and OrderList.tsx:58; seller OrderDetailView.tsx:212, RecentOrders.tsx:40 and SellerOrdersTable.tsx:67; admin OrderDetailView.tsx:99. Lanes B, S and A do not list them, so a delivered order still reads "Đang giao hàng" in every badge while the stepper says "Đã giao". The ui-orders requirement "OrderStatusBadge is the single status presentation" changes as well.
- S: `reasonForError` in bulkShip.ts maps by status code. The new SHIP_FROM_UNKNOWN is FailedPrecondition, so the bulk dialog would say "Trạng thái đơn không cho phép gửi (có thể đã huỷ hoặc đã gửi)", and TRACKING_CODE_NOT_ACCEPTED would read "Cập nhật thất bại". Bulk ship must use the refusal table (`sellerOrderError`), and a test must cover it.
- R1 misses the web contract. packages/web/contract/src/views/orders.ts imports Shipment, ShipmentCheckpoint and ShipmentStatus and exports ViewShipment, ViewShipmentCheckpoint and mapShipment (157-212 on main), and views/enum-coverage.test.ts:20,29,52-53 uses ShipmentStatus and mapShipment. After the messages are deleted from order.proto the web does not compile. No lane removes them either.
- R1 misses e2e and edge leftovers that its own "done when" grep finds: e2e/src/constants/gateway_endpoints.py:73-74, e2e/src/api/services/order_service.py:56-68 (with "SPX Express"), e2e/tests/e2e/flows/__init__.py:16,41, order_flow.py:90, features/order/admin_audit.feature:3 and edge/gateway/internal/edge/write_once_test.go:100, plus the FEATURES.yaml entries.
- contracts/event_types_contract_test.go: the map `consumedOverKafka` must gain `platform.logistics.v1.ParcelMoved` for contexts/ordering/order and contexts/messaging/notification. The test does not turn red without it, so nobody would notice. The file lies under contracts/** (owner P), but the entries are valid only after the code of E and N names the type, so E and N collide on a file that neither owns.
- No lane owns contexts/logistics/**. H's red test "the built event goes through the real OrderConsumer of logistics in a contract fixture" has to be written there, reading order's golden file as payment does in settlement/order_contract_test.go:30. The logistics README and FEATURES.yaml change too. The file list of H names only `order`.
- H's spec list misses the requirement "Admin order actions are visible in the audit log end to end" in order-admin-audit (scenario "Admin shipment appears in the audit log end to end", lines 178-181). It demands metadata `carrier`="SPX", which H removes and L6 forbids.
- N's spec list misses the scenario "Order work: A late seller is reminded once and ships without a tracking code" in notification-order-work (lines 273-277). It becomes false, because every hand-over now makes a code. In buyer-notifications the scenario "A shipment without a tracking code names the order instead" (106-109) goes with it.
- The in-memory store is wider than F1 and F4 say. fake/order.go:291-297 writes a cancel undo only when `XuAmount > 0`, and always with actor BUYER, so a test of actor DELIVERY or of the bearer on the fake proves nothing until that is changed. fake ListAutoCompletable (405-435) also needs the `delivered_at` condition of F8, but F1 limits the fake to lines 233-300.
- Platform voucher of a checkout over several shops. `releasePlatformVoucherIfCheckoutCancelled` (order/cancel.go:93-107) releases it only when all sibling orders are cancelled. F's red test "xu, voucher and stock back" and the words of W hold for a shop voucher or a single-shop checkout only. The draft should say so and add the case of a sibling that was delivered.
- ORDER HANGS FOR EVER WITHOUT A SIGN: logistics parks OrderShipped after 5 minutes. contexts/logistics/logistics/internal/app/app.go builds the order consumer with consume.Options{DLQTopic, Logger} only, so consume.DefaultRetryBudget (5 min, packages/go/pkg/consume/retry.go:15) applies. The erasure consumer beside it gets RetryBudget: untilStored. Sequence: logistics_db is down for 6 minutes; a seller hands over; order commits SHIPPED with a code and no timer; the logistics consumer gives up and writes order.events.logistics.dlq. No parcel ever exists, so no ParcelMoved comes, the order is not under 'Su co' (that lists parcels), ParcelEventRefused does not fire (it counts only refusals of `order`), and alerts.yml has no dead-letter alert. After L3 nobody can cancel or complete a SHIPPED order. The buyer reads 'Dang cho tao kien' for ever. This was harmless before L3, because the events had no parcel fields. It also contradicts ADR-0028 ('Seller hands over: works; the parcel appears later'). FIX: give the consumer of OrderShipped endless retries for errors that are not permanent, in L3 and released before `order`; no lane owns contexts/logistics today. Add an alert for its permanent refusals, or a check 'SHIPPED with a CC code for more than N minutes and no parcel'.
- FORWARD RELEASE WINDOW LEAVES ORDERS SHIPPED FOR EVER. The migration is an ArgoCD PreSync Job (infra/gitops/chart/templates/migrate-job.yaml), so it finishes while the OLD order pods still serve. Sequence: the migration sets delivered_at = shipped_at for today's rows; 30 s later a seller ships order X on an old pod: delivered_at NULL, a timer from the hand-over, OrderShipped without parcel fields; logistics skips it by design (withoutParcelFields); the new pod starts and ListAutoCompletable now asks for delivered_at. X never completes, cannot be received or returned, and nobody can cancel it. An order completed by an old pod in the window has delivered_at NULL, so every return is refused with ORDER_NOT_DELIVERED although its return window is open. The draft describes this only for a rollback. FIX: the repair must run after the old pods are gone as well, as a written release step or an idempotent start-up/sweep step, with the exact predicate of the next finding.
- THE REPAIR AFTER A ROLLBACK, AS WRITTEN, COMPLETES ORDERS THAT ARE STILL ON THE ROAD. The draft says to run by hand 'the statement of the migration (delivered_at = shipped_at)', and in the migration that covers all rows of status 3 and 4. Sequence: L3 ships A (CC code, parcel IN_TRANSIT); order is rolled back; the old version ships B; roll forward; the operator runs the statement. A gets delivered_at too. The buyer can now confirm receipt or open a return for a parcel that has not arrived. When A's parcel is RETURNED, the table answers 'SHIPPED, delivered: permanent', so there is no cancel, no refund and no stock, and a real DELIVERED sets no timer ('nothing'), so A stays SHIPPED for ever unless the buyer clicks. If the operator also copies the second half (tracking_number = '' for all), every live parcel loses its code and all its events are refused as 'code not the one of the order'. FIX: ship the repair as a script with a test, limited to orders that never announced a parcel: status 3 or 4, delivered_at NULL and tracking_number not matching ^CC[0-9]{10}$. It must also set auto_complete_at when that is NULL.
- ONE BAD ORDER STOPS ALL PARCEL EVENTS, WITHOUT AN ALERT. logistics.events has 1 partition (redpanda.yaml, -p 1), and lane E copies NewDisputeConsumer: MaxAttempts = MaxInt32, one record at a time. Only unknown order, wrong code and the state table are permanent; everything else is retried for ever. EndByParcel can fail for good on one order: undocalc.New/Decide returns an error (PlanUndo, store/undo.go), a CHECK of order_undos or orders_undone_check is violated, or an outbox builder fails. Sequence: parcel P1 is RETURNED, decideUndo fails each time, the offset never moves, and DELIVERED of every other order waits behind it. No order completes or is cancelled. Nothing is dead-lettered, so ParcelEventRefused stays 0, and alerts.yml has no lag alert. FIX: classify errors of the calculation and database constraint or data errors (SQLSTATE classes 22 and 23) as permanent; retry only outages; add an alert for 'the oldest unapplied ParcelMoved is older than X'. Red-first test: a poison order followed by a good one.
- BORNE BY AGORA: the draft states an outcome that the money design does not give. F4 writes borne_by = AGORA for LOST and DAMAGED and says 'in wave 1 the seller is paid nothing'. Money plan section 7 rule 8 says that an undo borne by Agora gets a second batch, SELLER + / COMPENSATION -, and M4 builds the balanced ledger. Sequence if M4 implements rule 8 for every undo: a paid order is LOST, payment refunds the buyer and also credits the seller with G - S - C in wave 1. For a lost COD order the amount is G - S, although nothing was ever credited, so if that exception is missing the seller gets 0 or a wrong amount. If M4 instead refuses AGORA as M3 does for goodwill (settlement/handler.go, impossibleGoodwill: 'Agora can not pay a goodwill refund yet'), the undo is REFUSED and the buyer's money does not move. On feat/one-decider a CANCEL ignores the bearer. The draft only says to 'check' this and names no decision for either result. FIX: make it a gate with a contract test in payment (CANCEL + DELIVERY + AGORA, paid and COD: BOOKED, exact seller amount), and fix with the money session whether compensation starts in wave 1 or the kind is held back until wave 3. Amounts of an undo never change, so orders lost in wave 1 cannot be corrected later by changing the row.
- RETURNS OPENED BY THE OLD VERSION BREAK 'no return is open when a parcel comes back' (F6). Sequence: L3 ships a COD order; order is rolled back; the old version accepts a return from SHIPPED (checkReturnable returns nil for SHIPPED); the sweeps approve it and then decide the refund. Its undo has channel SELLER_CASH and state SELLER_OWES, for cash that no courier ever collected. Roll forward; the parcel is RETURNED; EndByParcel cancels. Now one order has a cancel undo with NOT_COLLECTED and a return undo that tells the seller to pay cash, and that blocks his account deletion. If the return is still PENDING at the cancel, the cancel takes everything (decideUndo reads no reserved amounts for a cancel) and the sweeps later approve the claim and decide a refund on a CANCELLED order. FIX: EndByParcel must handle open claims in the same transaction (close or reject them, or refuse loudly), and RefundReturn, TransitionReturn and the sweeps must refuse a CANCELLED order. Name the case in the rollback section.
- THE ERASED BUYER IS RECOGNISED BY A TEXT. D4 compares the address with the constant erasedMask ('Đã xóa'). The money plan lists exactly this pattern as a defect (section 12, finding 2: 'recognised by the text "Đã xóa": a flag instead'). Sequence: a buyer types 'Đã xóa' as recipient name; GetDeliveryDetails answers erased = true with empty fields; the parcel cannot be delivered. The other way round, a changed mask text makes the service return masked strings as a real address. FIX: use a fact and not a text: a column such as address_erased_at set by EraseUser, or at least the missing keys province_code and ward_code that EraseUser removes.
- SHIP_FROM_UNKNOWN CAN BE PERMANENT, AND THE SELLER HAS NO WAY OUT. H6 covers 'listing down' and 'still unknown' but not a listing that is gone or hidden: GetListing answers NOT_FOUND for an unknown id or one the caller may not see. Sequence: a paid order placed without shop_id; the seller then removes the listing; the hand-over reads NOT_FOUND. If that is mapped to UNAVAILABLE as an error of listing, the seller retries for ever. If it is mapped to SHIP_FROM_UNKNOWN, the order is PAID, unshippable and not cancellable by the seller; only the buyer or staff can cancel, and the time limit after ship_by comes in wave 2. A buyer address without a province ends the same way. FIX: map NOT_FOUND to SHIP_FROM_UNKNOWN; have the text tell the seller to contact Agora; name the staff action (ForceFailSaga) in the runbook; count these refusals. Better, let checkout refuse such a cart from L3 on.
- A comparison between the two services. Question 6 leaves out the nightly check of final parcels against orders. The hangs above (parked OrderShipped, release window, blocked partition, refused event) all look the same from outside: SHIPPED, no delivered_at, and no live parcel or a final one. One read-only rule in the existing reconciliation job would catch all of them; without it each needs its own alert. At the least: a count of SHIPPED orders without delivered_at that are older than N days, with an alert.
- A way out for staff. After L3 no RPC moves a SHIPPED order except the parcel event. The runbook can only re-send a dead letter, and one that is permanent by the table (for example RETURNED on an order that is SHIPPED and delivered, or COMPLETED) will be refused again. Goodwill gives money back but no stock, no voucher and no final status. Say which audited action closes such an order, or say plainly that it needs SQL.
- An owner for contexts/logistics in the lanes. The retry budget of its order consumer has to change, its README and the comment 'no consumer yet' become wrong, and H writes a golden file that a logistics test reads. No lane may edit that folder.
- The order of release between `logistics` and `order`. The fixed consumer of logistics must be healthy before `order` starts to fill the parcel fields; the automatic order only says 'the other contexts'.
- Old order pods against the new unique index. Between the migration and the new pods, and after a rollback, a seller who types the same code for two orders hits orders_tracking_number_key. The old code maps only the constraint of `shipments` (store/shipment.go:145), so he gets an internal error instead of 'code taken'. Accept it in writing or test it.
- The down step of the migration does not say what happens to reservations with status 7 (WRITTEN_OFF) and to orders with cancel reasons 9 to 12. An older version reads 7 as 'release pending' in the saga view for ever. The rollback section names only the nightly check.
- A limit on how long an address can be read. GetDeliveryDetails refuses only an order without a code, so anyone with shipment.view can read name, phone and street of every order ever shipped, years after delivery. Audit records this but does not prevent it. Decide a rule, for example only while the parcel is not final plus some days; `order` can apply it from delivered_at and its status.
- Red-first tests for the points above: logistics_db down for longer than 5 minutes and the parcel still appears; an order shipped by the old version after the migration completes; the repair statement leaves an order on the road untouched; a poison record does not stop the next one; a cancel by delivery with a PENDING, an APPROVED and an already decided return; CANCEL borne by Agora is booked by payment with an exact seller amount.
- The late event after an outage. `at` is occurred_at, so when `order` hears DELIVERED more than 7 days late, auto_complete_at is already past and the next sweep completes the order at once; the buyer never sees the 'delivered, confirm or return' step. The return window from COMPLETED still protects him. State it as accepted, or use the later of occurred_at and now for the timer.
- Pre-start checks to add to the four listed: that the release of a COMMITTED voucher in `promotion` is on main (D1 depends on it, it exists on the M3 branches), and that M4 releases or holds the seller's money of a CANCELLED order whose undo is BOOKED, because until now no order was cancelled after its hand-over.

## Open after the L3 and L5 review

- A SHIPPED order whose goods a shop voucher paid wholly keeps its units and sales in `analytics` when staff gave the shipping back as goodwill and the parcel is then lost: `UndoDecided` has `before_value` = `order_value` and `platform_voucher_goods` = 0. Later: an explicit flag on `UndoDecided` that says this undo closes the goods (`packages/go/pkg/undocalc` computes it as `closedGoods`), used by `undoFacts` in place of its three conditions.
