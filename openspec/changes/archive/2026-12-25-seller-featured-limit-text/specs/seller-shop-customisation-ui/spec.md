## ADDED Requirements

### Requirement: A plan limit on featured listings is named to the seller

When `UpsertStorefront` fails with RESOURCE_EXHAUSTED and `ErrorInfo.reason` `PLAN_FEATURED_LIMIT`, `upsertStorefrontAction` SHALL return the error `Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại.`. Any other failure of `UpsertStorefront` SHALL return the generic Vietnamese message. The message of the server SHALL NOT be shown.

#### Scenario: Seller shop UI: too many featured listings for the plan names the plan limit
- **WHEN** `UpsertStorefront` answers RESOURCE_EXHAUSTED with reason `PLAN_FEATURED_LIMIT`, then with a reason the app does not know
- **THEN** the first save returns "Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại." and the second returns the generic message
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `names the plan limit on featured listings`
