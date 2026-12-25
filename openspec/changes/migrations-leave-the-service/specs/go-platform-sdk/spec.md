## ADDED Requirements

### Requirement: testkit gives each test its own migrated database

`testkit.MigratedDB` SHALL return a database of its own to each test, copied from one that the real bootstrap script and the migrations of the unit made.
`EmptyDB` SHALL return one without migrations. Both SHALL give the address of the service role and of the owner, and find the unit from the working directory.

#### Scenario: Tests do not share rows
- **WHEN** two tests ask for a database of the same folder and one writes a row
- **THEN** the other one does not see it
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestEachTestGetsItsOwnDatabase`

#### Scenario: The unit is found from the working directory
- **WHEN** a test inside a unit asks for an empty database
- **THEN** it gets one with the roles of that unit and an empty version table
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestTheUnitIsFoundFromTheWorkingDirectory`
