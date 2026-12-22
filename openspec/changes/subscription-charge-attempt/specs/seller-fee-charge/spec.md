## ADDED Requirements

### Requirement: A charge above any balance tells whether a reference is booked

`ChargeSellerFee` SHALL check the reference before the balance, under the per-seller ledger lock. A call with an amount no wallet can hold SHALL therefore return `ALREADY_EXISTS` when `reference_id` is booked with another amount and `FAILED_PRECONDITION` when it is free, and SHALL write nothing in either case. team-promotion relies on this to learn the outcome of its own earlier charge.

#### Scenario: An unpayable amount is rejected and tells a booked reference from a free one
- **WHEN** a service principal charges the largest 64-bit amount on a free `reference_id`, then books 199000 on it, then repeats the first call
- **THEN** the first call is rejected with `FAILED_PRECONDITION`, the last with `ALREADY_EXISTS`, and the seller has exactly one `SUBSCRIPTION_FEE` entry of -199000
- **VERIFIED BY**: team-payment `internal/rpc` `TestChargeSellerFeeUnpayableAmountTellsWhetherBooked`
