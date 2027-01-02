## ADDED Requirements

### Requirement: A limit of a move names its reason

A note over 200 characters SHALL be refused with `PARCEL_NOTE_LENGTH` and a batch of less than 1 or more than 50 moves with `PARCEL_MOVES_COUNT`, both of the domain `logistics` with the limits as metadata.

#### Scenario: Parcel limits: A limit names its reason

- **WHEN** staff send a note of 201 characters, no moves or 51 moves
- **THEN** each call fails `INVALID_ARGUMENT` with its reason
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/refusal_test.go` `TestAMoveOverALimitNamesItsReason`

