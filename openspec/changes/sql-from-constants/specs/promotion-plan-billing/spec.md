## ADDED Requirements

### Requirement: The plan catalogue stores no sentence

The table of the seller plans SHALL hold typed values only: it SHALL have no column for a sentence that describes a plan.

#### Scenario: A sentence for a plan is refused
- **WHEN** a sentence is written for a plan
- **THEN** the database refuses the unknown column
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/migration_test.go` `TestThePlanTableHoldsNoSentence`
