# gateway

The single edge of the Agora marketplace. It serves the platform contracts over **Connect**
(gRPC, gRPC-web and JSON over HTTP/1.1, plus HTTP/2 cleartext via h2c) on `:8080`, verifies the
caller's RS256 JWT, stamps the resolved principal as trusted gRPC metadata and forwards each call
to the owning upstream service. It also hosts a few edge-only HTTP endpoints (`/api/track`,
`/api/session/principal`, `/api/events/live`, `/api/admin/metrics`, `/healthz`).

**Bounded context:** edge routing and identity resolution. It owns **no database** and **no
domain logic** (AGENTS.md rules 1-3). Status: deployed service, part of the root
`infra/compose/services.yaml`.

## Contract

### Connect services (forwarded, one handler per service)

The gateway serves 28 services; each forwarded RPC is a thin forward to the upstream below. Registered in
`internal/edge/server.go`, dialed in `internal/upstream/clients.go`. Server reflection (v1 and
v1alpha) is served only when `GRPC_REFLECTION_ENABLED=true` (default off; accepted only when `ENV` is local or test).

| Contract service(s) | Upstream (env var) |
|---|---|
| identity `AuthService`, `AddressService`, `SessionService`, `AccountAdminService`, `PrivacyService`, `StaffService` | `identity` (`UPSTREAM_IDENTITY_ADDR`) |
| listing `ListingService` | `listing` (`UPSTREAM_LISTING_ADDR`) |
| search `SearchService` | `search` (`UPSTREAM_SEARCH_ADDR`) |
| engagement `EngagementService` | `engagement` (`UPSTREAM_ENGAGEMENT_ADDR`) |
| order `CartService` (including `AddBundleToCart`, authenticated callers only), `OrderService` (`ConfirmReceipt`: authenticated callers only) | `order` (`UPSTREAM_ORDER_ADDR`) |
| payment `PaymentService` | `payment` (`UPSTREAM_PAYMENT_ADDR`) |
| chat `ChatService` | `chat` (`UPSTREAM_CHAT_ADDR`); `StreamChat` goes to ai (`UPSTREAM_AI_ADDR`) |
| ai `AIService` | ai (`UPSTREAM_AI_ADDR`) |
| recommendation `RecommendationService` | ai (`UPSTREAM_RECOMMENDATION_ADDR`) |
| promotion `VoucherService`, `FlashSaleService`, `SubscriptionService`, `SponsoredService`, `XuService` | `promotion` (`UPSTREAM_PROMOTION_ADDR`) |
| notification `NotificationService` | `notification` (`UPSTREAM_NOTIFICATION_ADDR`) |
| analytics `AnalyticsQueryService` | `analytics` (`UPSTREAM_ANALYTICS_ADDR`) |
| referral `ReferralService`, sharing `SharingService` | `referral` (`UPSTREAM_REFERRAL_ADDR`) |
| verification / audit | `verification` / `audit` (`UPSTREAM_*_ADDR`) |
| eval `LabelingService`, `EvalAdminService`, `FeedbackService` | `eval` (`UPSTREAM_EVAL_ADDR`) |
| shop `ShopService` (every RPC; `ListShopsForStaff` needs `shop.view` and `SetShopSuspension` `shop.suspend`; `GetShop`, `ListMyShops`, `BatchGetShops` and `ListShopsForStaff` are reads, changes are sent once) | `shop` (`UPSTREAM_SHOP_ADDR`) |
| logistics `LogisticsService` (every RPC; `ListParcels`, `GetParcel` and `GetParcelStats` need `shipment.view`, `MoveParcel` and `MoveParcels` `shipment.edit`; `GetTracking` has no gate at the edge, the service admits the buyer, the seller or `shipment.view`; moves are sent once) | `logistics` (`UPSTREAM_LOGISTICS_ADDR`) |

`SponsoredService.ListMyAdCampaigns`, `PauseAdCampaign` and `ResumeAdCampaign` reject an anonymous caller with `Unauthenticated` at the edge before forwarding (`internal/edge/promotion_sponsored.go:72`); upstream codes pass through. `SponsoredService.RecordAdClick` is forwarded without a session check (`internal/edge/promotion_sponsored.go:56`).

`XuService.CheckIn` (write), `GetMyXu` and `ListMyXuEntries` (reads) are forwarded to `promotion` for a signed-in caller; the edge rejects an anonymous one (`internal/edge/promotion_xu.go`). `GetXuLiability` needs `xu.view`.

`ListingService.ListFeaturedListings` is a read that visitors may call; `SetFeaturedListings` is a change that is sent once; `listing` refuses a visitor on it.

`SubscriptionService.GetMySubscription` (read) and `CancelSubscription` (write) are forwarded to `promotion` (`internal/edge/promotion_subscription.go:72`, `:91`); the edge rejects an anonymous or missing principal with `Unauthenticated` before calling upstream (`requireAuthenticated`, `internal/edge/promotion.go:30`).

`StaffService` (`internal/edge/staff.go`) needs `staff.manage` on all twelve RPCs; every change (`CreateStaff`, `SetStaffGroups`, `CreateStaffGroup`, `UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword`, `SetOwner`) is sent once. `VoucherService` `DeactivateVoucher`, `UpdateVoucher` and `DeleteVoucher` need `voucher.edit`, `FlashSaleService/ListCampaigns` `campaign.view`, and `CancelCampaign` and `UpdateCampaign` `campaign.edit`.

`PaymentService.ListPaymentMethods` is forwarded as a read for every caller, visitors included.

The moderation procedures need a staff permission too, and `admin` opens none of them: `ListingService.ListModerationQueue` (read, `moderation.view`) and `ModerateListing` (`moderation.decide`), `EngagementService.ListReports` (read, `report.view`), `ResolveReport` (`report.decide`), `ListHiddenReviews` (read, `review.view`) and `HideReview` / `UnhideReview` (`review.hide`); changes are sent once and `listing` and `engagement` check again. `EngagementService.ListDisputes` (read, `dispute.view`) and `ResolveDispute` (`dispute.decide`) follow the same rule, and so does `OrderService.CloseDisputeHold` (`dispute.decide`, sent once). `OrderService.OpenDisputeHold` is internal and not routed (501).

`PaymentService.ListPayouts` (read, `payout.view`), `ResolvePayout` (write, one attempt, `payout.decide`), `ListProviderRefunds` (read, `refund.view`) and `ResolveProviderRefund` (write, one attempt, `refund.decide`) need a staff permission (`internal/edge/policy.go`); `payment` checks it again. So do `CreateAdjustment` (write, one attempt, `wallet.adjust`), `ListAdjustments` and `ListReconciliationItems` (reads, `wallet.adjust`) and `ListSellerDebts` (read, `wallet.view`). `PaymentService.GetOrderStatement` is a read without an edge scope gate, forwarded for every caller with the caller's principal; `payment` decides. The `OrderService` procedures of staff need a staff permission instead: `ListOrdersForStaff` `order.view` (read), `ListReturnsForStaff` `return.view` (read), `ForceFailSaga` `order.force_cancel`, `GetDeliveryDetails` `shipment.view` (read), `ListSellerCodFlags` `cod_flag.view` (read), `ResolveSellerCodFlag` `cod_flag.decide` and `CloseCashClaim` `return.decide`; changes are sent once, `admin` opens none of them and `order` checks again.

`OrderService.CreateGoodwillRefund` is a write that is sent once, without an edge scope gate: the seller of the order may call it, and `order` checks him or `payment.refund`. `OrderService.RetryUndoBooking` needs `refund.decide`, is a write that is sent once, and `order` checks it again. `OrderService.RecordGoodsBack` is a write that is sent once, without an edge scope gate: `order` allows only the seller of the return.

`OrderService.ListOrderUndos`, `QuoteUndo` and `ListUndoWork` are reads that may be repeated, without an edge scope gate: buyers, sellers and staff with different permissions call them, and `order` decides.

`SharingService.ListMyShareLinks` (read) and `DeleteShareLink` (write, one attempt) are forwarded with the verified principal and no edge scope gate; `referral` checks the owner.

`ReferralService.ListHeldRewards` (read) and `ResolveHeldReward` (write, one attempt) are forwarded for `referral.view` and `referral.decide`; `referral` checks the permission again.

`PaymentService.ChargeSellerFee` is not forwarded: it is service-to-service only (built in `payment` by payment-seller-fee-charge), the mux mounts `http.NotFoundHandler` on its procedure path (`internal/edge/server.go`), so the edge answers HTTP 404 as not routed and never calls `payment`.

RPCs of a served service that no forwarder implements answer `unimplemented` (HTTP 501) and never reach the upstream: `AIService` `ClassifyTags`, `ScreenListing`; `AnalyticsQueryService` `GetPlatformOrderSummary`, `ListRecentOrders` (the cockpit calls them itself); `AuditService.WriteAuditEvent`; `EvalAdminService.RecordEvalRun`; `ListingService` `ReserveStock`, `ReleaseStock`, `CommitReservation`, `ReturnStock`, `BatchGetReservations`; `OrderService` `HasCompletedOrder`, `GetUserObligations`, `ListOrderMoney`; `PaymentService` `GetPayoutObligations`; `VoucherService` `BindReservation`, `CommitReservation`, `ReleaseReservation`; `FlashSaleService` `ReserveFlashSaleStock`, `CommitFlashSaleStock`, `ReleaseFlashSaleStock`; `SearchService.GetListingStock`. Identity `PublicProfileService` and `ConsentLookupService` are not mounted at all.

Eval at the edge (`internal/edge/eval.go`): each forwarded RPC needs an authenticated principal with its scope before any upstream call (`requireScope`, `internal/edge/eval.go:19`; anonymous gets `UNAUTHENTICATED`, a missing scope `PERMISSION_DENIED`): `LabelingService` `NextTask` / `SubmitLabel` need `eval.label`, `EvalAdminService` `CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems` and `ResolveReviewItem` need `eval.admin`, `FeedbackService.RecordAssistantFeedback` needs `ai:use`. `NextTask`, `SubmitLabel`, `CreateBatch`, `ResolveReviewItem` and `RecordAssistantFeedback` are writes (never retried); the other admin RPCs are reads. `EvalAdminService.RecordEvalRun` is not forwarded: `EvalAdminForwarder` does not implement it, so the edge returns `Unimplemented` (service-to-service only). The principal headers are rebuilt from the verified token, so a client cannot claim a `service-*` principal. When `UPSTREAM_EVAL_ADDR` names no reachable `eval`, eval calls fail `Unavailable` and other routes keep working.

`AccountAdminService` at the edge: `ListUsers` needs `user.view` (read), `SetUserStatus` `user.set_status`, `CreateLabeler` needs `staff.manage` and `GetAccountStats` `insight.view`; the two changes are sent to `identity` as writes, never retried. `identity` checks again.

`SearchService.GetListingStock` is not forwarded: `SearchForwarder` does not implement it, so the edge returns `Unimplemented` (service-to-service only, ai calls `search` directly).

`RecommendationService.Recommend` rejects more than 50 `context_listing_ids` with `INVALID_ARGUMENT` before any upstream call (no truncation).

Upstream calls get a deadline (`CALL_TIMEOUT_SECONDS`). Idempotent reads (`callRead`) retry up to
`RETRY_MAX` times on `Unavailable`; writes (`callWrite`) never retry, and
a read that records something upstream (`ListSponsoredSlots`, `GetKycDocumentUrl`) is sent as a write.
`ResolveShareLink` is retried although it counts a click: a lost visit loses the referral of a user, a retry only counts a click twice. Upstream gRPC statuses map to
the matching Connect codes. An upstream `Unavailable` keeps its `ErrorInfo` details (domain and reason of each, no metadata)
behind the sanitized message, and every client-meaningful code (for example `RESOURCE_EXHAUSTED` with
`listing/PLAN_LISTING_LIMIT`) keeps them next to the upstream message (`internal/edge/forward.go`). Upstream metadata is dropped, except the keys in `publicMetadataKeys` on a `FAILED_PRECONDITION`, `INVALID_ARGUMENT`, `RESOURCE_EXHAUSTED` or `ALREADY_EXISTS`. The list is the `metadata` of each row of `contracts/testdata/refusal-reasons.json` and a test compares both directions. The promotion forwarders add `promotion.platform/PROMOTION_UNAVAILABLE`
when the upstream sent none (`internal/edge/promotion.go`). The seller RPCs `FlashSaleService` `ListMyCampaigns` / `CancelMyCampaign` and `VoucherService` `ListMyShopVouchers` / `DeactivateMyShopVoucher` are forwarded for any authenticated principal (`UNAUTHENTICATED` for anonymous) with no edge scope gate; `promotion` enforces `listing.write` and ownership.
`VoucherService` `ListMyVouchers`, `SaveVoucher` and `UnsaveVoucher` need any authenticated principal (no scope; `UNAUTHENTICATED` for anonymous) and are forwarded with the verified principal. `OrderService.HasCompletedOrder` is an internal RPC and is not routed (`501`).

Identity `AuthService` extras at the edge (`internal/edge/auth.go`): `CreateHandoffCode` needs an
authenticated principal, and so does `ChangePassword` (`UNAUTHENTICATED` for anonymous); `BecomeSeller` needs a `user` principal
(`UNAUTHENTICATED` for anonymous, `PERMISSION_DENIED` otherwise); `AuthService.GetMyAccount` needs any authenticated principal (no scope) and is forwarded with the verified principal only; `Register` stays public and forwards `referral_code` unchanged; `PeekHandoffCode` (read) and
`RedeemHandoffCode` (write) are open, the code is the credential. `SetMyEmail` and `ResendEmailVerification` need a
signed-in principal and carry `x-principal-sid`; `UpdateMyProfile` (write) needs a signed-in principal; `ConfirmEmail` (write) is open, the link token is the credential.
`RequestPasswordReset` and `ResetPassword` (writes, one attempt) are open too, behind the rate limit of the caller address.
`AccountMailService` is not routed (`404`).

Identity `PrivacyService` at the edge (`internal/edge/privacy.go`): every RPC (`RecordConsent`, `ListMyConsents`, `RequestAccountDeletion`, `CancelAccountDeletion`, `GetAccountDeletionStatus`, `ExportMyData`) needs a signed-in principal (`UNAUTHENTICATED` for anonymous) and is forwarded with the verified principal; only `RequestAccountDeletion` also carries `x-principal-sid` (`outgoingWithSID`, `internal/edge/privacy.go:76`) so identity keeps the calling session.

Verification extras at the edge (`internal/edge/verification.go`): `CreateKycUploadUrl` needs an
authenticated principal (`UNAUTHENTICATED` for anonymous); `ListKycSubmissions` needs `kyc.view`,
`GetKycDocumentUrl` `kyc.open_document` and `ReviewKyc` `kyc.decide`, from the `adminProcedures` map only; the `admin` scope opens none of them, and `verification` checks again. `GetVerificationStatus` has no edge gate. `GetPublicBadges` is open, anonymous included.

### Authorization at the edge

For every unary RPC and stream the interceptor chain runs, outermost first: request id, auth, logging,
rate limit (`internal/edge/interceptors.go`).

| Case | Result |
|---|---|
| No `Authorization: Bearer` header | Anonymous principal with `PUBLIC_SCOPES` |
| Bearer verifies (RS256 signature, `exp`, `kid` in JWKS) and its `sid` is not revoked | Principal from the token (`sub`, `typ`, `scopes`) |
| Bearer present but malformed, bad signature, unknown `kid`, expired or session revoked | `401 Unauthenticated`, never downgraded to anonymous |

The gateway checks only the token against the procedure policy, not per-RPC scopes. **Scope gates live in the services**; the
gateway forwards `x-principal-id`, `x-principal-type`, `x-principal-scopes`, `x-principal-sid` (the
token's `sid`, when present, and only to `AuthService` `BecomeSeller`, `ChangePassword`, `CreateHandoffCode`, `PeekHandoffCode`, `RedeemHandoffCode`, `ChangePassword`, `SetMyEmail` and `ResendEmailVerification`, and to `PrivacyService` `RequestAccountDeletion`, via `outgoingWithSID` in `internal/edge/forward.go`) and `x-request-id`, built fresh from the verified token so a client cannot spoof them. It also forwards
`x-client-ip` / `x-client-user-agent` (see `TRUSTED_PROXIES`): for audit, and a known address skips the login back-off of `identity`. Inbound `x-client-*` headers are
never copied through. The edge-level RPC gates are the `adminProcedures` map (`policy.go`): each
listed procedure needs an authenticated principal with its mapped scope (`ai:use` or a staff permission of `packages/go/pkg/staffperm`, which only a principal of type `user` passes; anonymous gets
`UNAUTHENTICATED`, otherwise `PERMISSION_DENIED`). The owning services enforce the rule again.

Logging: each `edge.request` line carries `principal_kind` (`user`, `service` or `anonymous`) and, for a
user or service, `principal_fp`, an HMAC fingerprint of the id under `LOG_KEY_FP_SECRET`, never the raw id
(`internal/edge/principal_log.go:10`). `*HandoffCode` procedures log no fingerprint, and the raw principal
id is replaced by `[redacted]` in logged upstream error text.

Rate limiting is a per-instance token bucket (`RATE_LIMIT_RPS` / `RATE_LIMIT_BURST`), keyed by
principal id, or for anonymous callers by the trusted-proxy client IP (the `X-Forwarded-For` entry honoured only from a `TRUSTED_PROXIES` peer, else the socket peer) on every Connect call, stream and plain-HTTP route except `/healthz`. `/api/track` has its own bucket (`TRACK_RATE_LIMIT_RPS` / `TRACK_RATE_LIMIT_BURST`), and so has the payment callback route (`CALLBACK_RATE_LIMIT_RPS` / `CALLBACK_RATE_LIMIT_BURST`). Idle buckets are evicted after 10 minutes.
The limit and the session denylist are per replica: with N replicas the effective limit is N times higher. That is accepted; put a
coarse limit at the ingress when there are two replicas.

### Edge HTTP endpoints

| Endpoint | Authorization | Behaviour |
|---|---|---|
| `GET /healthz` | none | `200 ok` |
| `GET /api/session/principal` | Bearer only; no token, an invalid token or a revoked session gets a bare `401` | `200` with `{principalId}`, the verified `sub` of the token (`session_principal.go`); `Cache-Control: no-store` |
| `GET`, `POST /api/payments/callback/{provider}` | none: the signature in the request is the proof, and `payment` checks it | Sends the raw query, headers (without `Authorization` and `Cookie`) and body (64 KiB, `413` above) to `PaymentService/HandleProviderCallback` as `service-gateway` with scope `payment.callback`, and returns the answer that `payment` built. Unknown provider `404`, any other failure `503`. The log line has no query, header or body |
| `POST /api/track` | none; principal resolved from the `Authorization` bearer or the `session` cookie, anonymous if absent or invalid | Accepts one beacon object or an array of up to 100 (body capped at 64 KiB, `413` above). Each beacon is validated on its own: an unknown `type`, an `ai_interaction` whose properties are not exactly `surface` and `action` from their closed sets, an `experiment_exposure` whose properties are not exactly `flag` and `variant` (each `^[a-z0-9][a-z0-9_.-]{0,63}$`), or an over-long field drops only that beacon. A malformed body, an empty batch, a batch over 100, or a batch with no valid beacon gets `400`. E-mail addresses, Vietnamese phone numbers and runs of 13 or more digits are masked in free-text fields. `shippingTier` and `paymentType` are kept only when they name a `ShippingTier` or `PaymentMethod` value without its prefix, and are left empty otherwise; the event carries each both typed (`delivery_tier`, `payment_method`) and as the deprecated text. Otherwise each valid beacon becomes a `TrackingEvent` and the response is `202` with `{accepted, dropped}`, even if the Kafka produce fails (logged). Accepted types (`beaconEventTypes`, `collector.go`): browse and commerce `view`, `click`, `add_to_cart`, `impression`, `remove_from_cart`, `begin_checkout`, `apply_promotion`, `search_filter`, `favorite`, `share`, `view_cart`, `add_shipping_info`, `add_payment_info`, `purchase`; activation and loop `sign_up`, `login`, `follow_seller`, `referral_redeem`, `daily_check_in`, `alert_subscribe`, `ai_interaction`; experiments `experiment_exposure`; GA4 aliases `view_item`, `select_item`, `view_item_list`. Consent: the `agora_consent` cookie (`v=1&a=0|1&m=0|1&p=0|1&ts=<epoch>`, parsed in `consent_cookie.go`) is stamped on every event. A missing or malformed cookie means all denied (version 0). Only `a=1` keeps `gaClientId`. Nothing is dropped for denied consent. |
| `GET /api/events/live?room=<room>` (SSE) | Per room, see below. A browser `EventSource` cannot set headers, so the `session` cookie is honored when `Authorization` is absent. | Charges the per-identity bucket on open (`429` when empty, no room created), echoes `X-Request-Id` and writes one `edge.request` line when the connection ends. Sends a `connected` event, then a heartbeat every 15 s, then any message broadcast to the room (nothing broadcasts yet, see Known gaps). The handler sets no CORS headers (no wildcard); CORS comes from the gateway-wide `CORS_ORIGINS` middleware. |
| `GET /api/admin/metrics` (cockpit) | Bearer only. No token or anonymous: `401`. Invalid token: `401`. No `insight.view` of a user: `403`. All checked before any upstream call. | Shapes a fixed payload from three sources, fetched concurrently: Prometheus (fixed PromQL set, `PROMETHEUS_URL`), `analytics` admin RPCs (24 h order total, revenue, recent paid orders and the 24 h tracking quality report; `tracking_quality.status`, `reasons` and `event_type` are written from the typed `health`, `issues` and `tracked_type`, an unknown health reads `UNSPECIFIED` and an unknown row type `unspecified`) and Jaeger (recent traces, fixed query: service `gateway`, last 1 h, limit 5, 2 s timeout). The browser supplies no query. A missing or unreachable source yields `null` figures, `prometheus_available=false` or empty `recent_orders` / `recent_traces`, never fabricated values. |

SSE room rules (`SSEHandler.authorizeRoom`, `realtime.go`):

| Room | Who may subscribe |
|---|---|
| `global`, `listing:<id>` | anyone |
| `user:<id>` | the verified user whose id equals `<id>` |
| `chat:<id>` | the buyer or the seller of thread `<id>`, as `chat` answers one `GetThreadMessages` call made as the caller at open. A stranger and an unknown thread get the same `403`; `503` when `chat` cannot answer, with one `edge.upstream_error` line that carries the request id and the upstream code |
| `ops:<id>` | user principal with `insight.view` |
| anything else, or an empty id | `403` |

An invalid or expired token gets `401`; an anonymous caller on a protected room gets `401`.

### Consumes

The upstream gRPC services above, `identity`'s JWKS over HTTP (`JWKS_URL`), Prometheus and
Jaeger for the cockpit, `identity.events` and `chat.events` (below).

## Events

| Direction | Topic | Type | Key | Notes |
|---|---|---|---|---|
| Produces | `KAFKA_ANALYTICS_TOPIC` (`analytics.events`) | `platform.analytics.v1.TrackingEvent` in an `EventEnvelope` (principal stamped from the edge-resolved identity) | session id, falling back to anonymous id, then listing id | Best-effort: a failed or slow publish (bounded by `TRACK_PUBLISH_TIMEOUT`) is logged and `/api/track` still returns `202`. The producer has no disabled mode. |
| Consumes | `IDENTITY_EVENTS_TOPIC` (`identity.events`) | `platform.identity.v1.SessionRevoked` in an `EventEnvelope`; other types ignored | n/a | Feeds the session denylist. |
| Consumes | `CHAT_EVENTS_TOPIC` (`chat.events`) | `platform.chat.v1.ChatMessage` in an `EventEnvelope`; other types ignored | n/a | Feeds the `chat:<thread id>` live rooms. |

Envelope and topics follow ADR-0002.

### Session revocation

`internal/revocation` consumes `SessionRevoked` into an in-memory denylist of session ids. After
local JWT verification the edge rejects (as `401`, same as any invalid token) a token whose `sid`
claim is denylisted. There is no call to identity.

- No consumer group: every replica reads every partition from the earliest offset, so a restart
  rebuilds the list. Topic retention must be at least the token TTL.
- An entry lives until the event's `expires_at` (24 h if absent), then is pruned.
- **Readiness waits for catch-up.** The gateway is NOT_SERVING until the consumer has read up to
  the end offset of every partition captured at start (an empty topic counts as caught up). Once
  caught up, a later broker outage does not change readiness. Without a broker at start the
  gateway runs but stays NOT_SERVING.
- OTel gauges (exported only when `OTEL_ENABLED=true`): `gateway_revocation_consumer_up`
  (alert on `0`), `gateway_revocation_consumer_lag`, `gateway_revocation_denylist_size`.
- A partition whose start offset equals its end offset (empty, or every record aged out) counts as caught up; only partitions with `end > start` are waited for. The lag gauge is recomputed every 5 s from polled end offsets minus the next offset to apply, so a stalled consumer reports a growing lag.
- Tokens without a `sid` (service tokens) are never checked against the denylist.

### Live chat rooms

`internal/chatfeed` sends one `chat.message` event to the open room `chat:<thread_id>` for each stored message. Its data is
`{"message_id": "..."}`: no text, sender or recipient. The browser reads the message through the normal call.

- No consumer group: every replica reads every partition and serves its own connections. It starts at the end of the topic.
- It never decides readiness. While Kafka is down the rooms stay open and the buyer app finds new messages with its poll.
- A record that cannot be decoded or has no ids is skipped, counted and logged with its partition and offset.
- OTel metrics (exported only when `OTEL_ENABLED=true`): `gateway_chat_feed_up`, `gateway_chat_feed_lag` (as of the last fetch),
  `gateway_chat_feed_skipped`.
- A deployed environment needs the buyer app and the gateway on one site, so that the browser sends the `session` cookie, and
  an ingress that does not buffer event streams.

## Data

None. The gateway has no database, no migrations and no local state beyond in-memory structures
(JWKS cache, rate-limit buckets, session denylist, SSE room registry).

## Configuration

Read by `internal/config/config.go` with the listed defaults. `.env.example` mirrors them;
`make check-env UNIT=edge/gateway` (`TestEnvExampleInSync`) fails if the two drift in either direction. This table
is not covered by that gate.

| Variable | Default | Meaning |
|---|---|---|
| `ENV` | none, **required** | `staging`, `stage`, `prod` and `production` are strict; a value outside `local`, `test`, `staging`, `stage`, `prod`, `production` fails startup naming `ENV` |
| `LOG_LEVEL` | `info` | Log level |
| `LOG_JSON` | `true` | JSON logs |
| `GRPC_HOST` | `0.0.0.0` | Listen host |
| `GRPC_PORT` | none, **required** | Listen port, must be 1-65535 (the edge serves Connect, gRPC and gRPC health here) |
| `SHUTDOWN_GRACE` | `10s` | Go duration; drain time on SIGINT/SIGTERM |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Go duration; health reports NOT_SERVING this long before the server stops |
| `MOCK_DATA` | empty | Adapter list; the gateway declares none, so any value fails boot (refused in staging/production) |
| `TRACK_PUBLISH_TIMEOUT` | `2s` | Go duration bounding one tracking publish |
| `UPSTREAM_SEARCH_ADDR` | `localhost:50052` | Required non-empty |
| `UPSTREAM_LISTING_ADDR` | `localhost:50051` | Required non-empty |
| `UPSTREAM_IDENTITY_ADDR` | `localhost:50053` | Required non-empty |
| `UPSTREAM_ENGAGEMENT_ADDR` | `localhost:50054` | |
| `UPSTREAM_ORDER_ADDR` | `localhost:50055` | |
| `UPSTREAM_PAYMENT_ADDR` | `localhost:50056` | |
| `UPSTREAM_CHAT_ADDR` | `localhost:50057` | |
| `UPSTREAM_AI_ADDR` | `localhost:50060` | ai; also used for `StreamChat` |
| `UPSTREAM_RECOMMENDATION_ADDR` | `localhost:50060` | ai |
| `UPSTREAM_PROMOTION_ADDR` | `localhost:50061` | |
| `UPSTREAM_NOTIFICATION_ADDR` | `localhost:50058` | |
| `UPSTREAM_ANALYTICS_ADDR` | `analytics:50059` | |
| `UPSTREAM_REFERRAL_ADDR` | `referral:50062` | |
| `UPSTREAM_VERIFICATION_ADDR` | `verification:50064` | |
| `UPSTREAM_AUDIT_ADDR` | `audit:50066` | |
| `UPSTREAM_SHOP_ADDR` | `shop:50068` | |
| `UPSTREAM_LOGISTICS_ADDR` | `logistics:50069` | |
| `UPSTREAM_EVAL_ADDR` | none, **required** | `eval`; empty fails startup (`.env.example` uses `eval:50067`, the root compose file `eval:50067`) |
| `DIAL_TIMEOUT_SECONDS` | `2` | Cap of the upstream reconnect backoff and min connect timeout |
| `TRACK_RATE_LIMIT_RPS` / `TRACK_RATE_LIMIT_BURST` | `5` / `20` | `/api/track` bucket per user or IP |
| `CALLBACK_RATE_LIMIT_RPS` / `CALLBACK_RATE_LIMIT_BURST` | `50` / `200` | `/api/payments/callback/{provider}` bucket per address |
| `AI_CALL_TIMEOUT_SECONDS` | `30` | Single-attempt deadline of the four AI generation RPCs |
| `STREAM_MAX_REQUEST_BYTES` | `16384` | Max `StreamChat` request message |
| `STREAM_REVOCATION_CHECK_SECONDS` | `5` | How often an open stream re-checks its session against the revocation denylist; a revoked session or expired token ends it with `unauthenticated` (also an authenticated `/api/events/live` SSE room: final `event: unauthenticated`, then close) |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; accepted only when `ENV` is local or test |
| `JWKS_URL` | none, **required** | `identity` `/.well-known/jwks.json` (`.env.example` uses `http://localhost:50063/...`) |
| `JWKS_CACHE_TTL` | `300` | Seconds, must be > 0. Also refreshed on an unknown `kid` (at most once per 10 s). Refreshes are single-flight; a stale cache serves a cached `kid` at once and refreshes in the background; a failed fetch is not retried for 10 s. |
| `PUBLIC_SCOPES` | `listing.read,search:read,shop.read` | Scopes of anonymous callers (comma-separated) |
| `RATE_LIMIT_RPS` | `20` | Per principal or per IP |
| `RATE_LIMIT_BURST` | `40` | |
| `CALL_TIMEOUT_SECONDS` | `5` | Deadline per unary upstream call (not applied to `StreamChat`) |
| `RETRY_MAX` | `2` | Retries for idempotent reads on `Unavailable` |
| `CORS_ORIGINS` | `http://localhost:3000` | Comma-separated allowed origins; credentials allowed; methods GET, POST, OPTIONS |
| `PROMETHEUS_URL` | `http://prometheus:9090` | Cockpit. Empty disables the source. |
| `JAEGER_QUERY_URL` | `http://jaeger:16686` | Cockpit traces. Empty disables the source. |
| `JAEGER_UI_URL` | `http://localhost:16686` | Browser-facing base for trace links |
| `TRUSTED_PROXIES` | empty | CIDRs, bare IPs or hostnames whose `X-Forwarded-For` is believed. Hostnames are re-resolved every 30 s; an unresolvable name trusts nobody. Empty trusts nobody: `x-client-ip` is the socket peer. The client is the rightmost XFF entry that is not itself trusted. Audit data only, never authorization. A malformed entry fails startup. |
| `KAFKA_BROKERS` | `localhost:9092` when `ENV` is local or test | Comma-separated; required when `ENV` is staging or production |
| `KAFKA_ANALYTICS_TOPIC` | `analytics.events` | |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Revocation source |
| `CHAT_EVENTS_TOPIC` | `chat.events` | Source of the live chat rooms |
| `OTEL_ENABLED` | `false` | Tracer and meter providers; also needed for the gRPC RED metrics and revocation gauges |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty (`.env.example` sets `http://localhost:4317`) | |
| `OTEL_SERVICE_NAME` | `gateway` | |
| `LOG_KEY_FP_SECRET` | a built-in development value when `ENV` is local or test | HMAC key for the principal fingerprints in logs; required when `ENV` is staging or production. On a cluster it comes from the Secret `gateway-env`, never a literal. |

The root compose file sets `TRUSTED_PROXIES=buyer,seller,admin,shipping` (the four Next apps), `KAFKA_BROKERS=redpanda:9092` and `RATE_LIMIT_RPS=1000` (burst 2000).

## Run locally

Root compose (from the repo root; the gateway publishes `8080:8080` and fetches JWKS from
`identity:50063`):

```bash
docker compose up -d --build gateway
```

The gateway is not in the `jobs` profile. Generate code before building the image (see Gotchas):
the image is built by `infra/docker/go.Dockerfile` with `UNIT=edge/gateway` and needs `packages/go/gen`.

Standalone (needs reachable upstreams and a JWKS endpoint):

```bash
cp edge/gateway/.env.example edge/gateway/.env     # gitignored; export its variables, `make` does not load it
make proto   # writes packages/go/gen; once, and after a proto change
make run UNIT=edge/gateway                 # go run ./cmd/server
```

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make test UNIT=edge/gateway` | `go test -race ./...` |
| `make check UNIT=edge/gateway` | **Merge gate**: `go vet ./...`, lint and format (`packages/go/.golangci.yml`), `go test -race ./...`, `check-env` |
| `make check-env UNIT=edge/gateway` | `.env.example` vs `internal/config` drift test |

Go 1.26; the root `go.mod` is the source for dependency versions (ADR-0023). There is no hosted CI; run `make check UNIT=edge/gateway` before opening a PR.

## Spec and verification

- Feature manifest: `FEATURES.yaml` (386 features: 3 `automated`, 383 `not-testable`). Session
  revocation and client-IP behaviour are also covered by `e2e/tests/e2e/features/auth/session_revocation.feature`.
- E2E coverage is verified in `e2e`: `make -C e2e features-check` and
  `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC
  (propose, apply with the `spec-dispatch` / `spec-to-e2e` skills, e2e, archive).

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- `coverage.out` and `coverage.summary` in this directory are test artifacts, not source.
- Health: `grpc.health.v1.Health/Check` is served over Connect on the edge port, before auth and
  rate limiting. Overall status (`""`) is SERVING once the JWKS was fetched and the revocation
  denylist caught up; `liveness` is independent. `GET /healthz` stays a process-only `200`.
- `JWKS_URL` is required: startup fails without it. An unreachable JWKS at boot does not fail
  boot: a background task retries every 5 s until the first fetch succeeds, and readiness stays
  NOT_SERVING until then.
- The gateway only verifies tokens. Never assume it enforces an RPC's scope; check the service.
- Request size and idle limits are constants, not settings: every service handler refuses a request message over 4 MiB (`resource_exhausted`, chat keeps `STREAM_MAX_REQUEST_BYTES`), and the HTTP server has `ReadHeaderTimeout` 10 s and `IdleTimeout` 120 s with no `ReadTimeout` or `WriteTimeout` (they would cut streams and SSE).
- `StreamChat` has no limit on its total length and `CALL_TIMEOUT_SECONDS` does not apply to it. It ends with `deadline_exceeded` when `ai` sends nothing for 45 s (a constant, `defaultStreamIdle`; time spent sending to the client does not count), and with `unauthenticated` when its session is revoked or its token expires (`STREAM_REVOCATION_CHECK_SECONDS`).
- The cockpit roster (`cockpitRoster` in `cockpit.go`) is a fixed list; `TestCockpitRosterCoversEveryServedService` fails when a served RPC service has no row or a row differs from `units.yaml`.
- State is per replica: rate-limit buckets, the denylist and the SSE registry are in memory.

## Known gaps

- **Only the `chat:` rooms have a feed.** The other rooms of `/api/events/live` deliver only the `connected`
  handshake and heartbeats. Their list in the code comments (flash-sale stock, notifications, `ops:orders`)
  describes intent, not a wired feed.
- The `session` cookie is honored by `/api/track` and `/api/events/live` but not by Connect RPCs,
  `/api/session/principal` or `/api/admin/metrics`, which read only the `Authorization` header.
- Revocation is fail-open and per replica. Edge-side admin gating is the `adminProcedures` map
  in `policy.go` (78 procedures: `ReviewKyc`, `ListKycSubmissions`, `GetKycDocumentUrl`, `ResolveDispute`, `HideReview`, `UnhideReview`, `ListHiddenReviews`, `ListDisputes`, `ListReports`,
  `ResolveReport`, `QueryAuditLog`, `ModerateListing`, `ListModerationQueue`, `ListOrdersForStaff`, `ListReturnsForStaff`, `ForceFailSaga`, `ListSellerCodFlags`, `ResolveSellerCodFlag`, `CloseCashClaim`, `CloseDisputeHold` (these seven, the three verification procedures above and `AccountAdmin` `ListUsers` / `SetUserStatus` by staff permission), `ListPayouts`, `ResolvePayout`, `ListProviderRefunds`, `ResolveProviderRefund`, `GetXuLiability`, `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems` and `ListSellerDebts` (these nine by the finance permissions), the five parcel RPCs of `LogisticsService` (`shipment.view`, `shipment.edit`), `GetDeliveryDetails` (`shipment.view`),
  `AccountAdmin` `ListUsers` / `SetUserStatus` / `CreateLabeler` / `GetAccountStats`, referral
  `ListHeldRewards` / `ResolveHeldReward`, seven analytics reports, promotion
  `DeactivateVoucher`, `UpdateVoucher`, `DeleteVoucher`, `ListCampaigns`, `CancelCampaign`, `UpdateCampaign`, and the
  nine eval RPCs with their `eval.label`, `eval.admin` or `ai:use` scope).
- Upstream connections use insecure transport credentials (ADR-0010 zero-trust is not applied at
  this hop).

## Links

- [`AGENTS.md`](../../AGENTS.md) for the rules (esp. 1, 2, 4 and 5) and the add-a-feature recipe.
- ADRs in `docs/adr/`: 0001 proto distribution, 0002 async broker, 0003 auth model
  (and its addendum on revocation and client context), 0004 observability, 0006 RS256/JWKS auth,
  0010 service zero-trust.
