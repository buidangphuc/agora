## REMOVED Requirements

### Requirement: Admin refunds are audited before they are applied

**Reason**: The refund and its audit entry move from `payment` to `order`; the capability is retired.

**Migration**: `goodwill-refunds`, "A staff refund is audited before it is decided".

### Requirement: Admin refunds fail closed when audit is unavailable

**Reason**: The refund and its audit entry move from `payment` to `order`; the capability is retired.

**Migration**: `goodwill-refunds`, "A staff refund fails closed when audit is unavailable".

### Requirement: A retried admin refund never double-refunds

**Reason**: The refund and its audit entry move from `payment` to `order`; the capability is retired.

**Migration**: `goodwill-refunds`, "A repeated staff refund is decided once".

### Requirement: Seller refunds are not audited and not affected by audit availability

**Reason**: The refund and its audit entry move from `payment` to `order`; the capability is retired.

**Migration**: `goodwill-refunds`, "A refund by the seller needs no audit".
