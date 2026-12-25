## MODIFIED Requirements

### Requirement: Admin-created flash-sale campaigns are audited

`FlashSaleService.CreateCampaign` called by a caller holding `promotion.admin` SHALL, after authn/authz and validation and with no `listing` lookup, write one `audit` event before the insert. The event SHALL have `action=flash_sale.admin_create`, `target_type=flash_sale`, `target_id` equal to the campaign id generated before the insert (the id returned in the response), `actor_id` equal to the admin's user id, and `metadata` key `listing_id` (a flash-sale campaign has no seller field and the service resolves no owner for admins, so the listing id replaces `seller_id`). IF the audit write fails, or times out, THEN the RPC SHALL return `Unavailable`, SHALL insert no campaign. A caller without `promotion.admin` (a seller, or a caller holding `admin` but not `promotion.admin`) creating a campaign SHALL take the seller path, SHALL write no event and SHALL NOT depend on `audit`.

#### Scenario: Admin creates a flash sale with an audit event
- **WHEN** an admin creates a flash-sale campaign on a listing owned by seller S through the gateway
- **THEN** the call returns OK and QueryAuditLog for target_type `flash_sale` and target_id equal to the returned campaign id returns exactly one event with action `flash_sale.admin_create`, the admin's id as actor_id and metadata `listing_id` equal to the listing
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/audit_test.go` `TestCreateCampaignAdminAudited`

#### Scenario: Seller creates a flash sale on their own listing
- **WHEN** seller S creates a flash-sale campaign on their own listing, including while `audit` is stopped
- **THEN** the call returns OK and QueryAuditLog returns no `flash_sale.admin_create` event for the returned campaign id
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/audit_test.go` `TestCreateCampaignSellerNotAudited`

#### Scenario: Admin flash sale makes no owner lookup
- **WHEN** an admin creates a flash-sale campaign and the listing client returns an error
- **THEN** the call returns OK and exactly one audit event is written
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestCreateCampaignAdminNoOwnerLookup`

#### Scenario: Audit down blocks an admin flash sale
- **WHEN** `audit` is stopped and an admin creates a flash-sale campaign
- **THEN** the call returns `unavailable`, and GetActiveFlashSale for that listing reports `active` false
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/audit_test.go` `TestCreateCampaignAuditDownUnavailable`

#### Scenario: Promotion audit precedes the campaign insert and carries the final id
- **WHEN** an admin creates a flash-sale campaign
- **THEN** the recorded call order is audit write, then repository insert, and the audit target_id equals the stored campaign id
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestCreateCampaignAuditBeforeInsertSameID`

#### Scenario: Promotion audit failure emits nothing for a flash sale
- **WHEN** the audit call errors or times out for an admin campaign
- **THEN** the call returns `Unavailable`, the repository holds no campaign
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestCreateCampaignAuditFailureFailsClosed`

#### Scenario: Invalid campaign writes no event
- **WHEN** an admin calls CreateCampaign with an empty listing_id
- **THEN** the call returns `InvalidArgument` and the AuditWriter is never called
- **VERIFIED BY**: `promotion` `internal/rpc` `TestCreateCampaignInvalidWritesNoAudit`

#### Scenario: Refused callers write no flash-sale event
- **WHEN** a buyer calls CreateCampaign, an anonymous caller calls it, and a seller calls it on another seller's listing
- **THEN** the calls return `permission_denied`, `unauthenticated` and `permission_denied` respectively and the AuditWriter is never called
- **VERIFIED BY**: `promotion` `internal/rpc` `TestCreateCampaignDeniedWritesNoAudit`
