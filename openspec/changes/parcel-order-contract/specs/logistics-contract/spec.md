## ADDED Requirements

### Requirement: The notices of a parcel have a code and typed reasons

`NotificationCode` SHALL name the notices of a parcel as 22 to 28: out for delivery, delivered, delivery failed, returning (buyer and seller) and order ended by delivery (buyer and seller). `NotificationParams` SHALL carry the reason of a failed delivery and the reason of the cancel as the enums `ParcelReason` and `CancelReason`, and `notification` SHALL keep them with the notice.

#### Scenario: Logistics contract: The notices of a parcel have fixed numbers

- **WHEN** the descriptor test reads `NotificationCode`
- **THEN** the numbers 22 to 28 hold the seven notices of a parcel
- **VERIFIED BY**: `contracts/logistics_contract_test.go` `TestParcelNoticesHaveFixedNumbers`

#### Scenario: Logistics contract: The reasons of a notice are enums

- **WHEN** the descriptor test reads `NotificationParams`
- **THEN** `parcel_reason` is 16 of type `ParcelReason` and `cancel_reason` is 17 of type `CancelReason`, both optional, and a reason is not sent as text
- **VERIFIED BY**: `contracts/texts_as_codes_contract_test.go` `TestTextsLeaveTheServicesAsFields`

#### Scenario: Logistics contract: A stored notice keeps the reasons

- **WHEN** `notification` stores a notice with every parameter and reads it back
- **THEN** the parcel reason and the cancel reason are unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestANoticeKeepsItsCodeAndEveryParameter`
