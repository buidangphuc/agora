## MODIFIED Requirements

### Requirement: Upstream calls carry the least-privilege principal chosen per call

`order` SHALL create its domain, identity and promotion connections with the SDK `upstream.NewClient`. It SHALL send `ReserveStock`, `CommitReservation`, `ReleaseStock` and `ReturnStock` of `ListingService` as the service principal `service-order` with exactly the scope `listing.write`, and `ValidateAndReserve`, `CommitReservation`, `ReleaseReservation`, `ReserveFlashSaleStock`, `CommitFlashSaleStock` and `ReleaseFlashSaleStock` of `promotion` as that principal with exactly the scope `promotion.reserve`, whether the call runs inside the request of a buyer or a seller or in background compensation. A `GetListing` call with no end-user principal in its context SHALL be sent as that principal with exactly the scope `listing.read` (the previous interceptor gave every unmarked call without a caller principal that identity; now only `GetListing` runs without an end-user principal: `GetActiveFlashSale`, the identity address lookups and the preview RPCs are only called from a buyer request from a buyer request, the handlers refusing an anonymous principal, so none of them needs a synthesized identity and none receives one). The hand-over SHALL read the listing of an order as `service-order` with exactly the scope `listing.read`, also inside the request of a user. Every other call SHALL forward the caller's principal unchanged and SHALL NOT add scopes. The buyer's `authorization` header SHALL NOT be forwarded on a service-principal call.

#### Scenario: Stock changes are sent as the service principal with the stock scope
- **WHEN** `ReserveStock` is called from a context that carries a buyer principal with scope `listing.read`
- **THEN** the upstream receives principal id `service-order`, type `service`, scopes exactly `listing.write`, and no `authorization` header
- **VERIFIED BY**: `order` `internal/upstream` `TestStockCallsCarryServicePrincipal`

#### Scenario: Voucher and flash holds are sent with the promotion scope
- **WHEN** `ValidateAndReserve` and `ReserveFlashSaleStock` are called from a context that carries a buyer principal
- **THEN** the upstream receives principal id `service-order`, type `service` and scopes exactly `promotion.reserve` on both calls
- **VERIFIED BY**: `order` `internal/upstream` `TestPromotionCallsCarryPromotionScope`

#### Scenario: A buyer read forwards the buyer principal unchanged
- **WHEN** `GetListing` and `GetActiveFlashSale` are called from a context that carries buyer principal `u-7` with scope `listing.read`
- **THEN** the upstream receives principal id `u-7`, type `user` and scopes exactly `listing.read` on both calls
- **VERIFIED BY**: `order` `internal/upstream` `TestBuyerReadsForwardBuyerPrincipal`

#### Scenario: A service-principal call does not forward the buyer token
- **WHEN** `CommitReservation` is called from a context that carries buyer principal `u-7` and an `authorization` header
- **THEN** the upstream receives no `authorization` header and no principal id `u-7`
- **VERIFIED BY**: `order` `internal/upstream` `TestServiceCallDoesNotForwardBuyerToken`

#### Scenario: A background read gets the read-only service scope
- **WHEN** `GetListing` is called from a context with no principal
- **THEN** the upstream receives principal id `service-order`, type `service` and scopes exactly `listing.read`
- **VERIFIED BY**: `order` `internal/upstream` `TestBackgroundReadGetsReadOnlyScope`

#### Scenario: Only GetListing gets a synthesized background identity
- **WHEN** `GetActiveFlashSale` and `ListAddresses` are called from a context with no principal
- **THEN** the upstream receives no principal id on both calls (nothing is synthesized), while `GetListing` from the same context receives `service-order`
- **VERIFIED BY**: `order` `internal/upstream` `TestOnlyGetListingGetsBackgroundIdentity`

#### Scenario: A hand-over reads the listing as the service
- **WHEN** the hand-over reads a listing from a context that carries a user principal
- **THEN** the upstream receives principal id `service-order`, type `service`, scopes exactly `listing.read` and no `authorization` header
- **VERIFIED BY**: `contexts/ordering/order/internal/upstream/principal_test.go` `TestAHandOverReadsTheListingAsTheService`

#### Scenario: Goods back: The return of units is a stock call like the others
- **WHEN** `ReturnStock` is called from a context that carries a seller principal without `listing.write` and an `authorization` header, and from one without a principal
- **THEN** both reach the upstream as `service-order`, type `service`, scopes exactly `listing.write`, and no `authorization` header
- **VERIFIED BY**: `contexts/ordering/order/internal/upstream/principal_test.go` `TestReturnStockIsSentAsTheOrderService`
