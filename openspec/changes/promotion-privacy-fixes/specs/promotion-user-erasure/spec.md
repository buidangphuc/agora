## ADDED Requirements

### Requirement: An error of promotion names no user

The error of a failed look-up of a seller's subscription or of a voucher by its code SHALL NOT hold the seller id or the code, because the error text is logged and an erasure does not reach the log.

#### Scenario: PRO-24 A failed look-up names no user and no voucher code
- **WHEN** the look-up of a subscription by seller id or of a voucher by code fails because the request was cancelled
- **THEN** the error text contains neither the seller id nor the code
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/error_text_test.go` `TestAFailedLookUpNamesNoUserAndNoVoucherCode`
