## ADDED Requirements

### Requirement: A seller reads the ledger as typed lines

`ListLedgerEntries` SHALL show each account of Agora that a batch touches as one line of the seller with the sign turned, under the types that sellers know: a sale as ORDER_SETTLEMENT and COMMISSION, a cash sale as COD_PLATFORM_SHARE, an undo as REFUND_DEDUCTION, XU_CLAWBACK, PLATFORM_VOUCHER_CLAWBACK and COMMISSION_REVERSAL, an undo in cash as COD_SHARE_REVERSAL, a compensation and its return as COMPENSATION, a payout and its return as PAYOUT, and a plan fee as SUBSCRIPTION_FEE. The lines of a seller SHALL add up to the balance. The reference of a line SHALL be the order for a sale, the undo for an undo and its compensations, the payout, or the reference of the fee. A payout line SHALL have the status of its payout, every other line COMPLETED.

#### Scenario: Balanced ledger: The lines of an order

- **WHEN** a seller lists his wallet after the worked sale and a return of 82396
- **THEN** it shows ORDER_SETTLEMENT +479000 and COMMISSION -22350 with the order id, and REFUND_DEDUCTION -75290, XU_CLAWBACK -7106, PLATFORM_VOUCHER_CLAWBACK -10377 and COMMISSION_REVERSAL +4638 with the undo id
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestTheLinesOfAnOrder`

#### Scenario: Balanced ledger: The lines add up to the balance

- **WHEN** random batches of every kind are written for two sellers and each lists his wallet page by page
- **THEN** the lines of each sum to his balance, no line is of the other one, and every kind and account of the ledger has a line or is named as one without
- **VERIFIED BY**: `contexts/payment/payment/internal/store/ledger_lines_test.go` `TestTheLinesAddUpToTheBalance`

#### Scenario: Balanced ledger: A payout line follows its payout

- **WHEN** a payout of 200000 is requested and then rejected, and another is completed
- **THEN** the first line reads PENDING and then REJECTED beside a second one of +200000 that reads REJECTED, and the other reads COMPLETED
- **VERIFIED BY**: `contexts/payment/payment/internal/store/ledger_lines_test.go` `TestAPayoutLineFollowsItsPayout`
