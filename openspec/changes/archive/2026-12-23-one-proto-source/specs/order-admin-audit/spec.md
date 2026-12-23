## ADDED Requirements

### Requirement: team-order writes audit events under its own service principal

team-order SHALL call `AuditService.WriteAuditEvent` through an `auditx.Writer` in `internal/upstream/audit.go` over the connection from `auditx.Dial(s.Audit, "service-team-order", "audit.write")`, with outgoing metadata `x-principal-id=service-team-order`, `x-principal-type=service` and `x-principal-scopes=audit.write` only, replacing any caller principal, bounded by the SDK write timeout of 2 seconds, without retry. `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV: team-order has no mode without an audit connection, so the audit gate always has a writer and an admin-path call fails with `Unavailable` and the message `audit trail unavailable` only when the audit write fails or times out.

#### Scenario: Order audit: Audit call carries the service principal only
- **WHEN** the audit writer sends WriteAuditEvent from a context carrying an admin's principal metadata
- **THEN** the outgoing metadata holds exactly principal id `service-team-order`, type `service` and scopes `audit.write`, and the admin's principal metadata is absent
- **VERIFIED BY**: team-order `internal/upstream` `TestAuditWriterUsesServicePrincipal`

#### Scenario: Order audit: Audit call is bounded by the timeout
- **WHEN** team-audit does not answer
- **THEN** the gate returns `Unavailable` within 3 seconds and the writer made exactly one attempt
- **VERIFIED BY**: team-order `internal/upstream` `TestAuditWriterTimeoutNoRetry`

#### Scenario: Order audit: Unset audit address yields no client
- **WHEN** team-order loads settings with `UPSTREAM_AUDIT_ADDR` unset in any ENV
- **THEN** the load returns an error naming `UPSTREAM_AUDIT_ADDR`, so no audit writer-less process can start
- **VERIFIED BY**: team-order `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`

#### Scenario: Order audit: Config exposes the audit address
- **WHEN** team-order loads settings with `ENV=local` and `UPSTREAM_AUDIT_ADDR` unset, then with `ENV=local` and the address set to "team-audit-svc:50066"
- **THEN** the first load returns an error naming `UPSTREAM_AUDIT_ADDR` and the second returns `Audit.Addr` equal to "team-audit-svc:50066"
- **VERIFIED BY**: team-order `internal/config` `TestUpstreamAuditConfig`

## REMOVED Requirements

### Requirement: team-order writes audit events as its own service principal

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "team-order writes audit events under its own service principal".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
