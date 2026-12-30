## REMOVED Requirements

### Requirement: The admin role is issued the order.admin scope

**Reason**: `identity` gives the scope to nobody and nothing asks for it.
**Migration**: `order.view`, `order.edit`, `order.force_cancel` and the return and flag permissions

### Requirement: The admin role is issued the promotion.admin scope

**Reason**: `identity` gives the scope to nobody and nothing asks for it.
**Migration**: the voucher and campaign permissions; ads belong to the seller
