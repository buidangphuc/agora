## REMOVED Requirements

### Requirement: Storefront validation rules are documented in the contract

**Reason**: `Storefront` and `UpsertStorefrontRequest` are gone from `listing.proto`.
**Migration**: `platform/shop/v1/shop.proto` documents the fields of a shop.
