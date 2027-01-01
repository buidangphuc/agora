## REMOVED Requirements

### Requirement: GetReturnRequest accepts a service principal with order.read

**Reason**: `engagement` was the only service that read a return. It asks `OpenDisputeHold` now.

**Migration**: "GetReturnRequest answers only the parties and staff". A service that has to know a return reads `ReturnChanged`.

## ADDED Requirements

### Requirement: GetReturnRequest answers only the parties and staff

`OrderService.GetReturnRequest` SHALL return the return request to the return's buyer, the return's seller and a user with `return.view`. Every other principal SHALL get `PERMISSION_DENIED`, a service principal with `order.read` too, because no service reads a return. `DecideReturn` SHALL keep refusing every principal except the return's seller and a user with `return.decide`.

#### Scenario: Return read: A service principal is refused
- **WHEN** `service-engagement` (type service, scope `order.read`) calls GetReturnRequest for a return
- **THEN** the call returns `PERMISSION_DENIED`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestServicePrincipalDenied`

#### Scenario: Return read: A user principal with the scope string is not a service
- **WHEN** a principal of type user carrying scope `order.read` but who is neither buyer, seller nor staff calls GetReturnRequest
- **THEN** the call returns `PERMISSION_DENIED`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestUserWithOrderReadScopeDenied`

#### Scenario: Return read: Another user is still denied
- **WHEN** a signed-in user who is neither the buyer nor the seller of the return calls GetReturnRequest
- **THEN** the call returns `PERMISSION_DENIED`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestStrangerDenied`

#### Scenario: Return read: Buyer, seller and staff keep access
- **WHEN** the return's buyer, the return's seller and a user with `return.view` each call GetReturnRequest
- **THEN** each call returns OK
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestPartiesAndAdminUnchanged`

#### Scenario: Return read: Anonymous caller is unauthenticated
- **WHEN** a caller without a principal calls GetReturnRequest
- **THEN** the call returns `UNAUTHENTICATED`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestAnonymousDenied`

#### Scenario: Return read: Unknown return
- **WHEN** a signed-in buyer calls GetReturnRequest with an id that does not exist
- **THEN** the call returns `NOT_FOUND`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetReturnRequestUnknownNotFound`

#### Scenario: Return read: The service principal cannot change a return
- **WHEN** `service-engagement` with scope `order.read` calls DecideReturn to approve
- **THEN** the call returns `PERMISSION_DENIED` and the return status is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnServicePrincipalDenied`
