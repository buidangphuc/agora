## ADDED Requirements

### Requirement: The checkout names itself

`/checkout` SHALL have one level-1 heading, "Thanh toán đơn hàng", also when it shows a notice in place of the steps. Its loading skeleton SHALL draw the same heading.

#### Scenario: The heading of the checkout

- **WHEN** the buyer opens `/checkout`
- **THEN** the page has one level-1 heading, also when it does not show the steps
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `names the page with one level-1 heading`
