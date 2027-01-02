## MODIFIED Requirements

### Requirement: One formatter writes money and xu

`packages/web/contract/src/views/money.ts` SHALL write an amount of money as `75.290đ`, xu as `7.106 xu` and both as `75.290đ và 7.106 xu`, leaving out a part that is 0. Every text about a refund, a return, a cancel, a wallet or a notice SHALL use it. Prices of products and the amounts of an order, a payment, a settlement, a wallet balance or ledger and a payout SHALL use it too: there is no second money formatter. The formatter SHALL take amounts above 2^53 without a loss.

#### Scenario: Undo words: One refund is written in one way

- **WHEN** 75290 and 7106, 75290 and 0, 0 and 7106, 0 and 0, and 9007199254740993 are written
- **THEN** they read `75.290đ và 7.106 xu`, `75.290đ`, `7.106 xu`, `0đ` and `9.007.199.254.740.993đ`, and a part that is 0 is not written beside another
- **VERIFIED BY**: `packages/web/contract/src/views/money.test.ts` `writes money and xu in one way`
