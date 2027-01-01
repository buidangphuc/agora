## MODIFIED Requirements

### Requirement: Every return status has a word for the filter of staff

The web contract SHALL give every `ReturnStatus` its own Vietnamese word for the tabs by which staff filter returns. A number that is not in the contract SHALL read "Không xác định". No page SHALL use these words for the state of a refund; that is the stage (`undo-words`).

#### Scenario: Older feedback: A status does not read as unknown

- **WHEN** the test walks every value of `ReturnStatus` and a number that is not in the contract
- **THEN** each value has its own word, and only the number reads "Không xác định"
- **VERIFIED BY**: `packages/web/contract/src/views/enum-coverage.test.ts` `has its own text for every value of the contract`
