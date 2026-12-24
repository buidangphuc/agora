## ADDED Requirements

### Requirement: A batch handler can dead-letter single records

`consume.BatchConsumer` SHALL treat a handler error that is or wraps a `consume.PartialError` as "the batch is handled except for these records": it SHALL write each record that the error names by its index to the DLQ, with its own error in the `dlq-error` header and the other headers of the per-record consumer, SHALL NOT call the handler again and SHALL then commit the whole batch. The dead-letter write SHALL follow the rules of every other one: a transient broker error is retried without calling the handler, and any other error ends `Run` without a commit. The key of a record SHALL NOT appear in the `dlq-error` header or in a log. WHEN the error names an index outside the batch, THE SYSTEM SHALL dead-letter the whole batch, so that no record is lost.

#### Scenario: Only the named records of a batch go to the DLQ
- **WHEN** a batch of 2 records is handled and the handler returns a `PartialError` that names the second one, with an error text that contains its key
- **THEN** the handler is called once, only the second record is on the DLQ, its `dlq-error` header has the fingerprint in place of the key, and the batch is committed once
- **VERIFIED BY**: `packages/go/pkg/consume` `TestPartialErrorDeadLettersOnlyTheNamedRecords`

#### Scenario: A failed dead-letter write of a named record commits nothing
- **WHEN** the handler names one record and its dead-letter write fails with an error that no retry can fix
- **THEN** `Run` returns the error and nothing is committed
- **VERIFIED BY**: `packages/go/pkg/consume` `TestPartialErrorDeadLetterFailureCommitsNothing`

#### Scenario: An index outside the batch dead-letters the whole batch
- **WHEN** the handler returns a `PartialError` that names record 5 of a batch of 2
- **THEN** both records are on the DLQ and the batch is committed
- **VERIFIED BY**: `packages/go/pkg/consume` `TestPartialErrorOutsideTheBatchDeadLettersAll`
