## MODIFIED Requirements

### Requirement: Forecast card shows real forecasts
The `/seller/analytics` page SHALL render a card titled "Dự báo nhu cầu 14 ngày" for the top 5 listings by revenue in the selected range, and for each listing whose forecast call succeeded with `is_cold_start` false SHALL show the 14 daily p10, p50 and p90 values, the suggested reorder point, the model version and the run date, all taken from `GetDemandForecast` with `horizon_days=14`.

#### Scenario: Seller with history sees the forecast
- **WHEN** a logged-in seller with at least 14 days of paid order lines on listing L and a forecast run after them opens `/seller/analytics`
- **THEN** the card lists L with 14 rows of date, p10, p50 and p90, a line "Điểm đặt hàng lại: N đơn vị" equal to the RPC `suggested_reorder_point` rounded up, the RPC `model_version` string and the `generated_at` date as `dd/mm/yyyy`
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/seller_forecast_card.feature` `Seller with history sees the forecast`

#### Scenario: Values are rendered exactly as served
- **WHEN** the gateway returns a forecast whose p10, p50 and p90 are 1.0, 2.5 and 4.0 for a date
- **THEN** that date row shows 1.0, 2.5 and 4.0 and no value is recomputed, smoothed or clamped by the frontend
- **VERIFIED BY**: `apps/seller/src/features/seller/ForecastCard.test.tsx` "renders served quantiles unchanged"

#### Scenario: Card covers only the top five listings of the range
- **WHEN** the seller has paid revenue on 7 listings in the selected range
- **THEN** the card shows exactly 5 listing sections, ordered by revenue descending, and `getDemandForecast` is called exactly 5 times
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` "forecasts only the top five listings of the range"

#### Scenario: Range tab selects the candidate listings
- **WHEN** the seller selects the "30 ngày" range tab
- **THEN** the URL contains `range=30d` and the revenue breakdown used to pick listings is requested with a `from` at midnight in Vietnam of the first of the 30 days, today included
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` "range tab scopes the listing pick"

#### Scenario: Forecast request is fixed at fourteen days
- **WHEN** `getDemandForecast` is called by the page
- **THEN** the RPC request has `horizon_days=14` and the `seller_id` of the session principal
- **VERIFIED BY**: `apps/seller/src/lib/gateway/analytics.test.ts` "requests a 14 day horizon for the principal"

#### Scenario: Gateway rejects the forecast call without a token
- **WHEN** `getDemandForecast` is called with a session token that the gateway rejects with `Unauthenticated`
- **THEN** the wrapper rejects with that error and the card shows "Dự báo tạm thời không khả dụng" without numbers
- **VERIFIED BY**: `apps/seller/src/lib/gateway/analytics.test.ts` "rejects on Unauthenticated"
