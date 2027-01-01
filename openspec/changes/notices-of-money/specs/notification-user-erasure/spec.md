## ADDED Requirements

### Requirement: An erased person gets no new notice

Before `notification` stores a notice of an order, a refund or a cancel, it SHALL check under the lock of the eraser whether the reader was erased, and SHALL then store none for that reader. It SHALL also store none for a reader whose account the event itself marks as erased, however old the erasure is. The other reader of the same event SHALL still be told.

#### Scenario: Notification erasure: Money that moves after an erasure

- **WHEN** a buyer is erased and an `UndoProgressed` of an old order arrives afterwards, and in another case at the same moment, 20 times
- **THEN** that buyer does not have a notice in the end, the event is acknowledged, no log line holds the id, and the seller of a second event still gets the own notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestAnErasedReaderGetsNoNotice`

#### Scenario: Notification erasure: Cash that moves after the mark was purged

- **WHEN** a buyer was erased 20 days ago and the hash is purged, then the seller reports the cash of one order and staff close that of another, and in another case a claim reaches an erased seller, each event marked by `order`
- **THEN** no notice is stored for the erased person, no log line holds the id, and the other party of the closed cash is told
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestCashThatMovesAfterTheMarkWasPurged`
