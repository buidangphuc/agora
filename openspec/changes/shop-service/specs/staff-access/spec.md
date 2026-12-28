## ADDED Requirements

### Requirement: The rights on shops

The catalogue SHALL hold `shop.view` and `shop.suspend` (sensitive, needs `shop.view`) in the area `shop`. The roles buyer, seller, admin and staff and visitors SHALL carry `shop.read`; seller and admin SHALL carry `shop.write`; the role `labeler` SHALL carry neither. `shop.import` SHALL be granted to no role. An account that is not active SHALL lose `shop.write`.

#### Scenario: Shop rights: Roles
- **WHEN** the scopes of each role and of a visitor are listed
- **THEN** they are as above, `shop.import` is not in any of them, and the labeler does not get a second scope
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/shop_scopes_test.go` `TestTheScopesOfAShop`; `edge/gateway/internal/config/config_test.go` `TestVisitorsReadShops`

#### Scenario: Shop rights: A restricted seller
- **WHEN** a seller is restricted, suspended or has an unknown status
- **THEN** the token has no `shop.write` and no `listing.write`, and still has `shop.read`
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/shop_scopes_test.go` `TestARestrictedSellerCannotManageTheShop`

#### Scenario: Shop rights: A sensitive permission
- **WHEN** the owner ticks "Tạm dừng cửa hàng" for a group
- **THEN** the page asks for a confirmation and ticks "Xem cửa hàng" too
- **VERIFIED BY**: `apps/admin/src/features/staff/CreateGroupForm.test.tsx` `suspending a shop asks for a confirmation`
