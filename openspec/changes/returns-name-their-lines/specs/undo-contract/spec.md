## MODIFIED Requirements

### Requirement: What order decides is kept for the tests of payment

The repository SHALL hold a file of random orders with the undos that `order` decides for them, written by the calculation and the event builder of `order`. A test of `order` SHALL fail when the file is not what they give. The file SHALL hold orders of each kind that has a rule of its own: vouchers that pay all goods or everything, xu only, cash with and without xu and voucher, an unpaid cancel, a claim that was cut, a cancel after the order was fully undone with a refund that Agora bears, all goods returned without the shipping fee, the same after a goodwill refund that Agora bears, the last return with the shipping fee, a return of value 0, all goods refunded without coming back, and a parcel that never came whose goods vouchers paid. Its returns of goods SHALL carry their lines.

#### Scenario: Answer contract: The series are what order decides

- **WHEN** the producer test plans the random orders again from their seed and builds the events
- **THEN** they equal `contracts/testdata/undo-series.json`, and each kind of order has at least 5 series
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_series_test.go` `TestTheSeriesAreWhatOrderDecides`

#### Scenario: Answer contract: A file that order did not write is refused

- **WHEN** one amount of a series is changed by hand, or a kind of order has fewer than 5 series
- **THEN** the check of the file fails and names the series or the kind
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_series_test.go` `TestASeriesThatOrderDidNotDecideIsRefused`

## ADDED Requirements

### Requirement: The events of a claim are kept for their readers

The tests of `order` SHALL keep one golden file of `ReturnChanged` for a new and for an approved return of goods, and the golden files of a decided return SHALL carry its lines, so that `notification` is tested on what `order` really sends.

#### Scenario: Return lines: A claim matches its golden file

- **WHEN** the producer test builds `ReturnChanged` of a new and of an approved return of two lines, and `UndoDecided` of the decided one, online and in cash
- **THEN** each equals its golden file, and a field that is missing or changed fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestTheClaimsMatchTheGoldenFiles`

#### Scenario: Return lines: A closed claim names its lines too

- **WHEN** an order with an open return of goods, on data from before its delivery was known, is cancelled
- **THEN** the `ReturnChanged` of the status CLOSED has the lines of the claim, and the `UndoDecided` of the cancel has none
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestAClosedClaimNamesItsLines`
