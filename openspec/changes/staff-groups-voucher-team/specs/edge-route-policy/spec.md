## REMOVED Requirements

### Requirement: Promotion admin procedures are gated on promotion.admin at the edge

**Reason**: Replaced by "Voucher and campaign procedures are gated on their staff permission at the edge".

**Migration**: Only `XuService/GetXuLiability` still needs `promotion.admin`.

## ADDED Requirements

### Requirement: Voucher and campaign procedures are gated on their staff permission at the edge

`gateway` SHALL require `voucher.edit` on `VoucherService/DeactivateVoucher`, `UpdateVoucher` and `DeleteVoucher`, `campaign.view` on `FlashSaleService/ListCampaigns`, and `campaign.edit` on `FlashSaleService/CancelCampaign` and `UpdateCampaign` before forwarding. An anonymous caller SHALL receive HTTP 401 and a verified caller without the permission HTTP 403, and `promotion` SHALL receive no call.

#### Scenario: Staff edge: Each procedure needs its permission
- **WHEN** a voucher member and a campaign member call the six procedures through the gateway
- **THEN** each is forwarded only for the member with its permission, and the other gets HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestPromotionProceduresNeedTheirStaffPermission`

#### Scenario: Staff edge: Old scopes are refused
- **WHEN** a token with `admin` and `promotion.admin` only, and a request without a token, call the six procedures
- **THEN** the answers are HTTP 403 and 401, and `promotion` gets no call
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestOldAdminScopesOpenNoPromotionProcedure`

### Requirement: StaffService is routed and gated on staff.manage at the edge

`gateway` SHALL route the five RPCs of `StaffService` to `identity` and SHALL require `staff.manage` on each. It SHALL send `CreateStaff`, `SetStaffGroups` and `CreateStaffGroup` once, without a retry.

#### Scenario: Staff edge: Only the owner reaches StaffService
- **WHEN** the owner, a voucher member and a visitor call each RPC
- **THEN** the owner is forwarded, the others get HTTP 403 and 401
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`

#### Scenario: Staff edge: A change is not sent twice
- **WHEN** `identity` answers `UNAVAILABLE` to `CreateStaff`
- **THEN** it receives one call and the client gets the failure
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestStaffChangesAreSentOnce`
