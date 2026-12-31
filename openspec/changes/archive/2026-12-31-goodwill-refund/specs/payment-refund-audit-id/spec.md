## REMOVED Requirements

### Requirement: Admin refund audit event carries the refund id

**Reason**: The audit entry moves to `order` with the refund, and its refund id is part of its metadata. The capability is retired.

**Migration**: `goodwill-refunds`, "A staff refund is audited before it is decided".
