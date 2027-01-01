## REMOVED Requirements

### Requirement: Order settlement lookup RPC

**Reason**: `GetOrderStatement` replaces `GetOrderSettlement`. Two calls for one fact would drift: the older one has no cash order and no correction.

**Migration**: Read `GetOrderStatement`. `credited` is the total of `ORDER_SETTLEMENT`, the other sums are the totals of their type with their sign, `net`, `commission_rate_bps` and `xu_credited` keep their names. Its shape and the comment on who may call it are held by `seller-money-contract` "Corrections, debts and the statement have their own calls".
