## MODIFIED Requirements

### Requirement: Open obligations block deletion

The system SHALL call `OrderService.GetUserObligations` and `PaymentService.GetPayoutObligations` with its service
principal before scheduling, and SHALL fail with `FAILED_PRECONDITION` naming the blocker category when
`open_buyer_orders`, `open_seller_orders`, `open_returns`, `open_refunds`, `available_balance`, `held_balance`, `pending_payouts` or
`debt_balance` is non-zero. The system SHALL fail closed with `UNAVAILABLE` when either call errors or exceeds 2 s.

#### Scenario: Open order blocks deletion

- **WHEN** a user with `open_buyer_orders = 1` calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with a message naming open orders and `deletion_requested_at` stays null

#### Scenario: Non-zero wallet balance blocks deletion
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWalletBalanceBlocks`

- **WHEN** a seller with `available_balance = 50000` calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with a message naming the wallet balance and the message contains no amount

#### Scenario: Pending payout blocks deletion

- **WHEN** a seller with `pending_payouts = 1` and zero balances calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` naming pending payouts
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionPendingPayoutBlocks`

#### Scenario: Obligations are checked for the caller only

- **WHEN** user A with no obligations calls `RequestAccountDeletion` while user B has an open order
- **THEN** the obligation calls carry A's id from the principal, never B's, and the request succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionObligationsCheckedForCallerOnly`

#### Scenario: Zero obligations on every counter allows deletion

- **WHEN** both obligation calls return all zeros for the user
- **THEN** the request succeeds and `erase_after` is set
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionZeroObligationsAllows`

#### Scenario: Payment service unreachable fails closed

- **WHEN** `GetPayoutObligations` times out after 2 s
- **THEN** the call fails `UNAVAILABLE` and `deletion_requested_at` stays null
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionPaymentTimeoutFailsClosed`

#### Scenario: Order service unreachable fails closed

- **WHEN** `GetUserObligations` returns an error
- **THEN** the call fails `UNAVAILABLE`, `GetPayoutObligations` result is not used and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionOrderErrorFailsClosed`

#### Scenario: Wallet debt blocks deletion
- **WHEN** a seller whose sale was paid out and then refunded, so that `debt_balance` is above 0, calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with the reason `WALLET_DEBT` and a message naming the wallet debt without an amount, and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWalletDebtBlocks`

#### Scenario: An open refund blocks deletion

- **WHEN** a user with `open_refunds = 1` and nothing else calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with the reason `OPEN_REFUNDS`, nothing is scheduled, and the buyer app says "còn khoản hoàn tiền chưa xong"
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionOpenRefundBlocks`, `apps/buyer/src/features/privacy/actions.test.ts` `names an open refund as the reason`
