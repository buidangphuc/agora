# Context map

The marketplace has twelve bounded contexts. A context is one language and one data boundary; it can hold more than one
deployable unit. Decision and the rule for creating or merging a service: [ADR-0020](../adr/0020-bounded-contexts-and-service-boundaries.md).
[ADR-0026](../adr/0026-split-by-responsibility.md) amends it: a service may also be split by responsibility.

[`units.yaml`](../../units.yaml) at the repository root is the machine-readable form: the directory, runtime name, port,
database, cluster kind, risk tags, subdomain kind and (from its target path) context of every unit, the allowed
synchronous calls with the setting that carries each address, and the unit that owns a spec. It wins where this page
differs. Tools read it through `tools/asdlc/units.py`. `tools/asdlc/repo_doctor.py` checks it:

- fails when a directory is not in the map, when a unit of the map has no directory, or when a `FEATURES.yaml` lies
  outside the units;
- fails when the port, database, image or cluster kind of a unit differs from compose, `postgres-init` or `gitops`;
- fails when `infra/compose/services.yaml` gives a unit the address of another unit and the call is not declared, or
  sets an `UPSTREAM_*_ADDR` that names no unit;
- fails when `ai` code reads an `*_ADDR` setting that no declared `ai` call names (a bind address such as
  `:9464` is ignored), or when the default of an `*_ADDR` or `*_URL` setting names a unit it has no declared call to;
- warns when a declared call is used neither by compose nor by the caller's code.

It reads compose and names, not call sites. An address in a GitOps manifest, or one hard-coded in a Go service, is not
seen.

## Contexts

| Context | Units (subdomain kind) | Data owned |
|---|---|---|
| Identity & Trust | `identity` (generic), `verification` (supporting) | `identity_db`: users, sessions, consents, addresses, login history, handoff codes. `verification_db`: KYC submissions, documents and upload grants, plus the encrypted KYC bucket |
| Catalog & Discovery | `listing`, `search` (core) | `listing_db`: listings, variants, categories, featured products, bundles, stock reservations. `search_db`: saved searches, plus the OpenSearch read model |
| Ordering | `order` (core) | `order_db`: carts, orders, sagas, returns, listing sales |
| Logistics | `logistics` (core) | `logistics_db`: parcels, their history, collected cash, erased users |
| Payment | `payment` (supporting; money, so held to the core standard) | `payment_db`: transactions, undos, balanced ledger, payout requests, money received from and sent back through the provider |
| Promotion & Growth | `promotion`, `referral` (core) | `promotion_db`: vouchers, flash sales, ad campaigns, seller subscriptions, xu accounts with check-ins. `referral_db`: codes, referrals, rewards, share links |
| Shop | `shop` (core) | `shop_db`: shops, erased owners, open image deletions |
| Community | `engagement` (supporting) | `engagement_db`: reviews, Q&A, favorites, follows, collections, view history, disputes, reports |
| Messaging | `chat`, `notification` (supporting) | `chat_db`: threads, messages. `notification_db`: notifications, preferences, alert subscriptions |
| AI | `ai`, `eval`, `modelserve`, `langfuse-setup`, `finetune`, `recsys`, `featurestore` (core) | `eval_db`: labels, judge scores, trace snapshots. Qdrant collections, Redis features |
| Analytics | `analytics`, `forecast` (supporting) | Warehouse, Parquet exports, forecasts in Redis DB 3 |
| Audit | `audit` (generic) | `audit_db`: audit events |

Outside the contexts: `gateway` (edge), the four apps in `apps/` (delivery), and `contracts`,
`gitops`, `e2e`, `packages/web` (shared contract and tooling).

No service call or event connects Engagement with Messaging, or Analytics with AI, so they are separate contexts. Analytics
and AI are still linked by a batch file export: `featurestore` reads the Parquet files that `analytics` writes to the
shared `analytics_data` volume and builds the datasets `recsys` trains on.

## Synchronous calls

| Caller | Callee and use |
|---|---|
| order | listing (listing, bundle, stock), identity (address), promotion (voucher, flash-sale and xu holds), audit |
| promotion | listing (listing), order (completed order), payment (seller fee), audit |
| listing | promotion (seller entitlements), ai (listing screening), shop (shop of the seller), audit |
| referral | audit |
| shop | audit |
| logistics | audit |
| payment | order (order), verification (KYC gate on payouts), audit |
| identity | order and payment (open obligations before account deletion), audit |
| engagement | order (order, return request), identity (display name of a reviewer), audit |
| notification | shop (shop names), identity (profile names, account mails) |
| chat | listing (listing owner), identity (display name of a sender) |
| verification | audit |
| search | ai (tag classification in the indexer), modelserve (embeddings, reranking) |
| eval | identity (consent) |
| ai | listing (listing), search (listings, stock), eval (run history, from an offline script) |
| langfuse-setup | gateway and ai (offline experiments) |

The gateway calls every service, the web apps call only the gateway, and `e2e` calls the web apps and the gateway.

The root compose does not set the address for ai to eval or the langfuse-setup experiments; those calls run only where the
setting is supplied.

Two facts follow:

- 30 calls between services cross a context boundary while they serve users or consume events. The only declared calls inside
  a context are in AI: ai to eval, langfuse-setup to ai. Merging the services inside any other context would remove
  none of the calls.
- Identity & Trust, Catalog & Discovery, Ordering, Payment and Promotion & Growth call each other in a cycle, so they
  share one availability: if one is down, the flows that call it stop. The declared list keeps the cycle from growing.
  Reducing it needs its own design.

## Events

| Topic | Producer | Consumers |
|---|---|---|
| `listing.events` | listing | search, engagement, notification, analytics |
| `order.events` | order | payment, notification, referral, search, analytics, logistics |
| `logistics.events` | logistics | order, notification (`ParcelMoved`) |
| `payment.events` | payment | order (`PaymentSettled`, `UndoMoneyChanged`), notification (`PayoutChanged`, `SellerBalanceChanged`, `UnmatchedMoneyChanged`) |
| `engagement.events` | engagement | order, search, analytics |
| `referral.events` | referral | `ReferralAttributed`, `ReferralRejected`: promotion. `ReferralRewardReleased`: notification, promotion |
| `shop.events` | shop | listing, promotion |
| `chat.events` | chat | notification, gateway (live rooms) |
| `identity.events` | identity | `UserErased`: ai, analytics, chat, listing, engagement, eval, logistics, notification, order, payment, promotion, referral, search, shop, verification and recsys. `UserRegistered`: promotion, referral. `UserStatusChanged`: listing, order, payment, promotion. `SessionRevoked`: gateway. `AccountMailRequested`: notification |
| `analytics.events` | gateway | analytics, recsys (nearline) |

## Relationships

| Upstream | Downstream | Type |
|---|---|---|
| Identity & Trust | all | Published language (`identity.events`) and open host service. Mutual with Ordering and Payment through the obligations check |
| Catalog & Discovery | Ordering | Customer/supplier: Ordering drives stock reserve, commit, release and the return of units |
| Promotion & Growth | Ordering | Partnership: holds are part of the checkout saga, and promotion reads orders back |
| Ordering | Payment | Partnership through events in both directions; payment also reads orders |
| Promotion & Growth | Catalog & Discovery | Customer/supplier for entitlements; mutual, because promotion reads listings |
| Payment | Promotion & Growth | Customer/supplier for seller fees |
| Identity & Trust (KYC) | Payment | Customer/supplier: payout gate |
| Ordering, Community | Catalog & Discovery (search) | Conformist read model fed by events |
| Catalog & Discovery, Ordering, Payment, Logistics, Promotion & Growth | Messaging | Conformist consumer |
| Ordering | Logistics | Customer/supplier: a parcel is made from `OrderShipped`; `ParcelMoved` flows back and moves the order |
| Ordering | Community | Customer/supplier; `OpenDisputeHold` holds the money before a dispute is stored, `DisputeChanged` flows back |
| Shop | Catalog & Discovery, Messaging, Promotion & Growth | Published language (`shop.events`) and open host service; all fall back when it is down |
| AI | Catalog & Discovery | Customer/supplier for screening, tags and embeddings; the assistant reads the catalog back |
| Audit | order, promotion, referral, listing, payment, identity, engagement, verification, shop, logistics | Open host service; the caller fails closed |
| all | Analytics | Conformist consumer |
| Analytics | AI | Customer/supplier through the Parquet export that `featurestore` reads |

## Known weak spots

- `engagement` is the least cohesive unit: disputes lean to Ordering.
- `promotion` also holds seller monetisation (`internal/subscription`, `internal/sponsored`).
- `verification` has no direct call to or from `identity`; the grouping is by language.
- Share links live in `referral` ([ADR-0022](../adr/0022-merge-sharing-into-referral.md)) but have no code link to referral codes; a listing or shop link uses them too.
- `chat.proto` carries both buyer-seller chat and AI token streaming, which the gateway routes to `ai`.
