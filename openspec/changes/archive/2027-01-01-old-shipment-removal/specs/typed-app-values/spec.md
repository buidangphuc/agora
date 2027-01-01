## MODIFIED Requirements

### Requirement: The audit catalogue is closed

The actions and target types of an audit event SHALL be constants of `packages/go/pkg/auditx` that equal
`contracts/testdata/audit-catalogue.json`. `WriteAuditEvent` SHALL refuse any other action or target type, an empty one included,
with `INVALID_ARGUMENT` and store nothing. The services SHALL use the constants. A name that no service writes any more and that only rows of older versions carry SHALL stay in the list, named in the contract test with that reason. `/admin/audit` SHALL offer both filters as
selects over the same lists with Vietnamese labels, and SHALL show the Vietnamese name beside the code in the table.

#### Scenario: Typed values: An unknown audit name is refused
- **WHEN** a service writes an event with the action `review.hidden`, the target type `Review` or no target type
- **THEN** the write fails `INVALID_ARGUMENT` and the log stays empty
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/catalogue_test.go` `TestWriteAuditEventRefusesANameOutsideTheCatalogue`, `contexts/audit/audit/internal/audit/audit_test.go` `TestWriteValidation`

#### Scenario: Typed values: Every name of the catalogue is accepted
- **WHEN** a service writes each action and each target type of the shared list
- **THEN** every write succeeds
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/catalogue_test.go` `TestWriteAuditEventAcceptsEveryNameOfTheCatalogue`, `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

#### Scenario: Typed values: No service writes a literal audit name
- **WHEN** a service builds an audit event with a literal, or the shared list holds a name that no service writes and that is not listed with a reason
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/audit_catalogue_contract_test.go` `TestEveryAuditEventUsesTheCatalogueConstants`

#### Scenario: Typed values: The audit filters are selects
- **WHEN** an admin opens the audit page for cancelled flash sales
- **THEN** both filters are selects that show "Flash sale" and "Hủy flash sale", and their options equal the shared list
- **VERIFIED BY**: `apps/admin/src/features/admin/AuditLogView.test.tsx` `offers the two fixed sets as selects with Vietnamese labels`, `apps/admin/src/features/admin/domain/auditCatalogue.contract.test.ts` `offers exactly the actions and target types that audit accepts`
