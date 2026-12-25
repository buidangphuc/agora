## ADDED Requirements

### Requirement: The xu calls are routed for signed-in users and the xu report for promotion.admin

`gateway` SHALL route `XuService/CheckIn`, `GetMyXu` and `ListMyXuEntries` for every signed-in caller without a scope, and SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`. It SHALL require `promotion.admin` on `XuService/GetXuLiability` before forwarding.

#### Scenario: Xu edge: the report needs promotion.admin
- **WHEN** a caller with `admin` only, and a caller with `admin` and `promotion.admin`, call `GetXuLiability` through the gateway, and a signed-in user without a scope calls the other three
- **THEN** the first gets HTTP 403 and `promotion` receives no call, and each other call reaches `promotion` once
- **VERIFIED BY**: `edge/gateway/internal/edge/xu_test.go` `TestXuCallsNeedNoScopeExceptTheReport`
