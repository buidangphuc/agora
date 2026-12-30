# remaining-staff-access Specification

## Purpose
Who of the staff reads insights, the audit log, plans, held rewards and the AI quality pages, and that nobody holds the old scopes `admin`, `order.admin` and `promotion.admin`.

## Requirements

### Requirement: The catalogue holds the last seven permissions

The permission catalogue SHALL hold `insight.view` (area `insight`), `audit.view` (area `system`, sensitive), `referral.view` and `referral.decide` (area `promotion`, the second sensitive and with the first as its view), `plan.view` (area `plan`), and `eval.admin` and `eval.label` (area `ai`). All seven SHALL be grantable to a group. The owner SHALL hold them through the catalogue. The role `labeler` SHALL keep `eval.label`.

#### Scenario: Remaining rights: Contract and constants agree
- **WHEN** the catalogue file and the Go constants are compared
- **THEN** they are equal and none is missing or extra
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`

#### Scenario: Remaining rights: A decision needs its view
- **WHEN** the owner saves a group with `referral.decide` and without `referral.view`
- **THEN** the call is refused and no group is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_remaining_rights_test.go` `TestReferralDecideNeedsItsView`

### Requirement: Nobody holds the old scopes

`identity` SHALL give the scopes `admin`, `order.admin` and `promotion.admin` to no role and no group. The role `admin` SHALL stay the mark of an owner and SHALL give the scopes of a seller and the whole catalogue. No gate for a user token in a Go service, in the gRPC server of `ai`, in the gateway or in the three apps SHALL name one of the three. The scope `admin` of an API key on the REST routes of `ai` is not a user token and SHALL stay.

#### Scenario: Old scopes: The owner's token
- **WHEN** the owner signs in
- **THEN** the token has every permission of the catalogue and none of the three old scopes
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/old_scopes_test.go` `TestNoRoleHoldsAnOldScope`

#### Scenario: Old scopes: A token with only the old scopes opens nothing
- **WHEN** a user token with exactly `admin`, `order.admin` and `promotion.admin` calls each gated procedure of the gateway, the cockpit and the live room `ops`
- **THEN** each call is refused with HTTP 403 and no upstream receives a call
- **VERIFIED BY**: `edge/gateway/internal/edge/old_scopes_test.go` `TestTheOldScopesOpenNothing`

#### Scenario: Old scopes: No gate names them again
- **WHEN** the source of the services, the gateway and the apps is searched for a gate on an old scope
- **THEN** only the REST routes of `ai` are found, and a new gate fails the repository checks with its file and line
- **VERIFIED BY**: `tools/asdlc/tests/test_old_scopes.py` `test_no_gate_names_an_old_scope`

### Requirement: Insights have one right

`GET /api/admin/metrics`, the live room `ops`, the seven report procedures of `AnalyticsQueryService`, its platform-wide sales procedures and `AccountAdminService.GetAccountStats` SHALL need `insight.view` of a principal of type user, at the gateway where they are routed and in the service. A member with `insight.view` SHALL read the analytics of any seller; a seller SHALL read its own as before. A service principal SHALL get no answer through the name `insight.view`.

#### Scenario: Insight rights: By caller
- **WHEN** a visitor, a buyer, a member with every other permission, a service that carries the name, and a member with only `insight.view` call each procedure of `analytics` that is not for sellers
- **THEN** the visitor gets `UNAUTHENTICATED`, the last member an answer and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/insight_right_test.go` `TestPlatformReportsNeedInsightView`

#### Scenario: Insight rights: The cockpit page
- **WHEN** a member with only `insight.view` opens the admin app
- **THEN** the app starts at `/admin/cockpit`, all panels are read and no link leads to a page the member cannot open
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` `serves a member with insight.view alone`

### Requirement: The audit log has one right

`AuditService.QueryAuditLog` SHALL need `audit.view` of a principal of type user, at the gateway and in `audit`. `/admin/audit` SHALL be in the menu of its holder only.

#### Scenario: Audit right: By caller
- **WHEN** a visitor, a seller, a member with every other permission, a service that carries the name and a member with only `audit.view` query the log
- **THEN** the visitor gets `UNAUTHENTICATED`, the last member the entries and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/audit_view_test.go` `TestTheLogNeedsAuditView`

### Requirement: Held rewards have two rights and their own page

`ListHeldRewards` SHALL need `referral.view` and `ResolveHeldReward` SHALL need `referral.decide` of a principal of type user, at the gateway and in `referral`. `/admin/referrals` SHALL list the rewards for `referral.view` and offer the decision only with `referral.decide`. `/admin/cases` SHALL exist no more: with a tab that moved earlier it SHALL redirect to the page of that tab, `?tab=cod` to `/admin/cod-flags`, and otherwise to `/admin/referrals` with `status` and `cursor`.

#### Scenario: Referral rights: One permission each
- **WHEN** a visitor, a buyer, a service that carries both names and members with exactly one permission call both procedures
- **THEN** only the holder of the permission of the procedure gets an answer, and a refused decision writes no audit entry and changes nothing
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/staff_right_test.go` `TestEachHeldRewardCallNeedsItsPermission`

#### Scenario: Referral rights: The page by permission
- **WHEN** members with `referral.view`, with both permissions and with neither open `/admin/referrals`
- **THEN** the first sees no action, the second sees the actions, the third sees "Không có quyền" and nothing is called
- **VERIFIED BY**: `apps/admin/src/app/admin/referrals/page.test.tsx` `shows each part by its permission`

#### Scenario: Referral rights: Old links
- **WHEN** `/admin/cases`, `/admin/cases?status=RELEASED&cursor=c1`, `/admin/cases?tab=cod` and `/admin/cases?tab=reports` are opened by the owner
- **THEN** they lead to `/admin/referrals`, the same with its status and cursor, `/admin/cod-flags` and `/admin/reports`
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `leads every old cases link to its page`

### Requirement: Plans and AI quality have their rights

`/admin/plans` SHALL need `plan.view`. `/admin/eval/batches` SHALL need `eval.admin` and be in the menu, `/label` SHALL need `eval.label`, and the procedures of `eval` SHALL keep their scopes. `/admin/eval/labelers` and `AccountAdminService.CreateLabeler` SHALL need `staff.manage`, so a member of an AI team cannot create accounts. Each server action SHALL ask for the permission of its page before a call.

#### Scenario: AI quality rights: A team member
- **WHEN** a member with `eval.admin` and `eval.label` signs in, opens the batches, `/label` and `/admin/eval/labelers`, and calls `CreateLabeler`
- **THEN** the app starts at `/admin/eval/batches`, the first two open, the third says "Không có quyền" and the call is refused with 403
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `opens the AI quality pages by permission`; `contexts/identity/identity/internal/rpc/staff_remaining_rights_test.go` `TestCreateLabelerNeedsStaffManage`

#### Scenario: AI quality rights: Plans
- **WHEN** a member with `plan.view` and one without it open `/admin/plans`
- **THEN** the first sees the plans, the second "Không có quyền" and nothing is called
- **VERIFIED BY**: `apps/admin/src/app/admin/plans/page.test.tsx` `opens with plan.view only`

### Requirement: Only the seller of a listing advertises it

`CreateAdCampaign`, `ListMyAdCampaigns`, `PauseAdCampaign` and `ResumeAdCampaign` SHALL need `listing.write`, and `CreateAdCampaign` SHALL check that the caller owns the listing for every caller, the owner of the marketplace included. No staff permission SHALL open them, and they SHALL write no audit event.

#### Scenario: Ad rights: The owner of the marketplace has no exception
- **WHEN** the owner of the marketplace creates an ad for the listing of a seller
- **THEN** the call is refused with `PERMISSION_DENIED`, no campaign is stored and no audit event is written
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/ad_owner_test.go` `TestOnlyTheSellerAdvertisesAListing`

### Requirement: A user speaks for itself in the AI service

On the gRPC server of `ai`, `ChatCopilot` SHALL refuse a `seller_id` other than the id of a user principal, and `Recommend` SHALL serve a user principal as itself, whatever scopes it holds. `Recommend` SHALL pass the ids of the request through for a service principal, as before.

#### Scenario: AI identity: The owner cannot borrow a seller
- **WHEN** a user with every permission and with the old scope `admin` calls `ChatCopilot` with the id of another seller and `Recommend` with the id of another user
- **THEN** the first is `PERMISSION_DENIED` and the second is computed for the caller
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_user_identity.py` `test_a_user_speaks_for_itself`

### Requirement: The two new teams work end to end

A group with `insight.view`, and a group with `referral.view` and `referral.decide`, SHALL each be enough for their work and SHALL open nothing of the other.

#### Scenario: Remaining teams: The insight team reads the cockpit
- **WHEN** a member with `insight.view` signs in
- **THEN** the cockpit opens with its reports, `/admin/audit` and `/admin/referrals` say "Không có quyền", and `QueryAuditLog` and `ListHeldRewards` answer HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/insight_and_referral_teams.feature` `Remaining teams: The insight team reads the cockpit`

#### Scenario: Remaining teams: The referral team opens its page from an old link
- **WHEN** a member with both referral permissions opens `/admin/cases` and then `/admin/cockpit`
- **THEN** the first leads to `/admin/referrals` with the list, the second says "Không có quyền"
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/insight_and_referral_teams.feature` `Remaining teams: The referral team opens its page from an old link`
