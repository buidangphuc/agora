## MODIFIED Requirements

### Requirement: Plan limits are typed and say unlimited

`GetEntitlements` SHALL answer `plan_limits` with an allowance for listings and for featured listings (`unlimited`, or a `count`), the
analytics level and priority support. `ListPlans` SHALL send the same limits for each plan and no sentence, and the seller and admin apps SHALL write the benefits of a plan from them. No number SHALL stand for unlimited. The seller plan page SHALL show "Không giới hạn" for an
unlimited allowance and no line when the allowance could not be read.

#### Scenario: Typed values: The plan table keeps typed limits
- **WHEN** a plan row is written with a text number, a missing allowance, a negative count or an unknown analytics level
- **THEN** the table refuses it, and the seeded plans have typed limits
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestThePlanTableKeepsOnlyTypedLimits`, `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestTheSeededPlansHaveTypedLimits`

#### Scenario: Typed values: An unread allowance is not shown
- **WHEN** the entitlements of the seller could not be read
- **THEN** the plan page shows no line "Số tin tối đa"
- **VERIFIED BY**: `apps/seller/src/app/seller/plans/page.test.tsx` `shows no allowance when it could not be read`

#### Scenario: Typed values: The plan catalogue sends the limits of each plan
- **WHEN** `ListPlans` is called
- **THEN** each of the three plans carries its limits
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/entitlements_contract_test.go` `TestListPlansSendsTheLimitsOfEveryPlan`

#### Scenario: Typed values: The apps write the plan benefits from the limits
- **WHEN** the seller or admin app shows a plan
- **THEN** it lists the listings, the featured listings (none for a count of 0), the analytics level and priority support, and no row for a missing limit or an unknown level
- **VERIFIED BY**: `packages/web/contract/src/views/plans.test.ts` `writes the free plan without a featured row`, `packages/web/contract/src/views/plans.test.ts` `gives no row for missing limits or an unknown analytics level`, `apps/seller/src/lib/gateway/promotion.test.ts` `Paid plan prices show as whole VND per term: termDays is mapped`, `apps/admin/src/lib/gateway/campaigns.test.ts` `maps tiers, prices and features`
