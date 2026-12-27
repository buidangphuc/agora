## MODIFIED Requirements

### Requirement: Audit action naming rule and catalogue are documented

The `WriteAuditEventRequest` comment SHALL state the action naming rule `<entity>.<verb>`, state that every call allowed by a staff permission or by the owner's right, elsewhere by `admin` (order: `order.admin`; promotion ads: `promotion.admin`), to a catalogue RPC is audited even when that caller owns the resource, and list the catalogue: `review.hide`, `kyc.review`, `dispute.resolve`, `listing.admin_update`, `listing.admin_delete`, `order.force_fail`, `order.admin_status_update`, `return.admin_status_update`, `shipment.admin_create`, `payment.admin_refund`, `voucher.platform_create`, `flash_sale.admin_create`, `ad_campaign.admin_create`. The wire of `WriteAuditEventRequest`, `WriteAuditEventResponse` and `AuditEvent` SHALL NOT change.

#### Scenario: Naming rule and catalogue are present
- **WHEN** a reader opens the `WriteAuditEventRequest` comment
- **THEN** it contains the text `<entity>.<verb>` and each of the 13 action strings above
- **VERIFIED BY**: 14-string comment assertion in `auditquery_roundtrip_test.go` (tasks 2.1)

#### Scenario: Write wire is unchanged
- **WHEN** the descriptors of `WriteAuditEventRequest` (`actor_id = 1`, `action = 2`, `target_type = 3`, `target_id = 4`, `metadata = 5`), `WriteAuditEventResponse` (no fields) and `AuditEvent` (fields 1-7) are inspected
- **THEN** every field keeps its name, number and type and no field is added or removed
- **VERIFIED BY**: descriptor assertion in `auditquery_roundtrip_test.go` (tasks 2.1) plus `make contract-breaking`

#### Scenario: Action missing from the catalogue is caught
- **WHEN** the comment on `WriteAuditEventRequest` lacks the naming rule or any one of the 13 action strings
- **THEN** the comment assertion fails and the contract slice is not done
- **VERIFIED BY**: 14-string comment assertion in `auditquery_roundtrip_test.go` (tasks 2.1)

#### Scenario: Uniform admin-path wording and non-admin exclusion
- **WHEN** a reader opens the `WriteAuditEventRequest` comment
- **THEN** it states that a caller allowed by a staff permission or the owner's right, elsewhere holding `admin` (order: `order.admin`; promotion ads: `promotion.admin`), is audited even when they own the resource, and that a caller without that right (permission denied for the admin path) is never audited
- **VERIFIED BY**: comment-text assertion in `auditquery_roundtrip_test.go` (tasks 2.1)

### Requirement: Workspace rule that admin mutations audit first

Root `AGENTS.md` SHALL gain a rule in section 3: an RPC allowed by a staff permission or by the owner's right, elsewhere by the `admin` (order: `order.admin`; promotion ads: `promotion.admin`) scope, including an admin who owns the resource, SHALL write an `audit` event (naming actor, `<entity>.<verb>` action and target) before applying the change, and SHALL return `Unavailable` with no change when the audit write cannot be made. `.claude/agents/auth-scope-reviewer.md` SHALL list the violation as a BLOCKING item and its CLEAN output SHALL name the admin-path RPCs it checked for an audit write.

#### Scenario: AGENTS.md carries the rule
- **WHEN** a reader opens section 3 of `AGENTS.md`
- **THEN** it holds the rule text naming the staff permissions and `admin`/`order.admin`/`promotion.admin`, "including an admin who owns the resource", "`audit` event first", `Unavailable` and "no change", and the existing rules 1-5 are unchanged
- **VERIFIED BY**: grep assertions on `AGENTS.md` (tasks 3.2)

#### Scenario: Reviewer flags an unaudited admin mutation
- **WHEN** the auth-scope-reviewer reads a diff in which an RPC mutates state only because the caller holds `admin` and no audit write precedes the mutation
- **THEN** its definition instructs it to report a BLOCKING finding, and to report a BLOCKING finding as well when the audit failure is swallowed so that the mutation still proceeds
- **VERIFIED BY**: grep assertions on `.claude/agents/auth-scope-reviewer.md` for the check text and the fail-closed wording (tasks 3.3)

#### Scenario: Owner path is not flagged
- **WHEN** the reviewer reads a diff where the same RPC is reachable by a resource owner who lacks the `admin`/`order.admin`/`promotion.admin` scope
- **THEN** its definition states that path needs no audit write and is not a finding, while a caller holding the admin scope is audited even when they own the resource
- **VERIFIED BY**: grep assertion on `.claude/agents/auth-scope-reviewer.md` for the owner-path exemption (tasks 3.3)
