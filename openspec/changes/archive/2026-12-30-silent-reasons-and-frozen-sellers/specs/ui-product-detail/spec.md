## ADDED Requirements

### Requirement: The product page states the real return window

The product page SHALL state "15 ngày trả hàng", the return window that `order` applies by default (`RETURN_WINDOW` 360h), and SHALL NOT state another number of days. A test SHALL fail when the text and the default of `order` differ.

#### Scenario: Return window: The page and the system agree
- **WHEN** the product page is rendered and the default of `RETURN_WINDOW` is read from the source of `order`
- **THEN** both are 15 days
- **VERIFIED BY**: `apps/buyer/src/domain/returnWindow.contract.test.ts` `the page states the return window of order`

#### Scenario: Return window: An unreadable default is an error
- **WHEN** the default of `RETURN_WINDOW` cannot be found in the source of `order`
- **THEN** the test fails instead of passing without a comparison
- **VERIFIED BY**: `apps/buyer/src/domain/returnWindow.contract.test.ts` `a missing default fails`
