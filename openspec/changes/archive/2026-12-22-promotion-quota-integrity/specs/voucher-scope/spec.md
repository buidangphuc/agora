## MODIFIED Requirements

### Requirement: The scope is reported on every authorised caller path

The `ValidateAndReserve` handler SHALL copy the service result's scope and shop into `ValidateAndReserveResponse.scope` and `seller_id` for a SERVICE principal holding `promotion.reserve` and for any other authenticated principal calling inside its own `preview:<principal id>:` namespace; a preview SHALL write no hold. The handler SHALL keep refusing a service principal without `promotion.reserve` and a caller outside its preview namespace with `PERMISSION_DENIED`, an anonymous caller with `UNAUTHENTICATED`, and an empty `reservation_id` with `INVALID_ARGUMENT`, and SHALL create no hold in those cases.

#### Scenario: The order service receives the scope
- **WHEN** the order service principal (scope `promotion.reserve`) reserves a valid shop voucher through the gRPC handler
- **THEN** the response carries `scope=VOUCHER_SCOPE_SHOP` and the voucher's `seller_id`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveHandlerEchoesScope`; `team-promotion/internal/voucher/voucher_test.go` `TestValidateAndReserveReportsShopScope`, `team-promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReserveHandlerEchoesScope`

#### Scenario: A buyer preview receives the scope
- **WHEN** a buyer reserves a valid platform voucher with reservation id `preview:<buyer id>:abc`
- **THEN** the response has `valid=true`, `scope=VOUCHER_SCOPE_PLATFORM` and no hold exists for that reservation id; the discount is computed for the buyer id of the principal, not the request's `buyer_id`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewEchoesScope`; platform-e2e `features/promo/voucher_scope.feature` "A buyer preview receives the scope"

#### Scenario: A buyer outside the preview namespace is denied
- **WHEN** a buyer reserves with reservation id `preview:<another user id>:abc`, or with an id that has no `preview:` prefix
- **THEN** the call fails `PERMISSION_DENIED` and no hold exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`; `team-promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReservePreviewNamespaceDenied`

#### Scenario: A service without the reserve scope is denied
- **WHEN** a service principal without scope `promotion.reserve` calls `ValidateAndReserve`
- **THEN** the call fails `PERMISSION_DENIED` and no hold exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveServiceWithoutScopeDenied`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** a caller with no principal calls `ValidateAndReserve`
- **THEN** the call fails `UNAUTHENTICATED` and no hold exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveAnonymousUnauthenticated`

#### Scenario: An empty reservation id is rejected
- **WHEN** the order service calls `ValidateAndReserve` with an empty `reservation_id`
- **THEN** the call fails `INVALID_ARGUMENT` and no hold exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveEmptyReservationIDInvalid`

#### Scenario: A store failure is a generic internal error
- **WHEN** the voucher store fails during `ValidateAndReserve`
- **THEN** the call fails `INTERNAL` with a generic message that names no store detail
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveStoreFailureInternal`
