# Wave 3 of typed codes, with the shipping app

Built 2026-12-31 on `main` after PRs 217, 218 and 219. Package L4 belongs to `plans/logistics` and was built in the same run.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| C4c analytics, gateway, engagement, chat, eval | typed-tracking-codes | 1 | none | Room kinds have their own package `edge/gateway/internal/rooms`; the prefix `anon:` of the visitor key stays, because it feeds the event id |
| C6 one label table | one-label-table | 2 | 6 findings, all fixed: a filter with its own words, a client component that imported generated code, missing deltas | Admin reads the tables through `src/domain/labels.ts`, because its boundary check forbids the direct import. Words changed on screen: the KYC filter, "Đã bác bỏ", the voucher scope "Cửa hàng" |
| L4 shipping app | shipping-app | 2 | 6 findings, all fixed: a redirect loop after a revoked session, a password change that lost its session, a dialog that forgot its frozen request | Every move opens a dialog |
| Integration | none | none | A single move without an answer said that nothing had moved; it now says that it may have | none |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` with stores: gateway, analytics, engagement, chat, eval | in the description of the PR |
| `next build` of shipping, admin, seller, buyer | in the description of the PR |
| `tools/ci/parts.py repo` | green |

Not run, and why: the e2e runs on `dev` after the merge. To look at there: `admin/shipping_app`, `ops/cockpit_metrics`, `admin/cockpit_real_data`, `admin/moderation_team`, `admin/insight_and_referral_teams`, `admin/kyc_queue`, `seller/kyc_upload`, `seller/seller_plans`, `seller_marketing_hub`, `frontend/{admin_cases_ui,dispute_cases_ui,seller_ads_ui,user_enforcement_ui}`, `journeys/buyer_full_funnel_journey`, the features in `tracking`, `analytics` and `chat`. The seed for the shipping account was not tried against a real gateway.

Release: `analytics` and `edge` together.

## Left open

| Point | Where it goes |
|---|---|
| Labels of orders, payments, wallet, payouts and returns | C6b, after M4 |
| Cookie rows of the shipping app in `docs/legal` | the owner decides on the legal text |
| The e2e settings file of staging was not read; it may need `SHIPPING_BASE_URL` | the owner, when staging gets the app |
| Client components that import generated enums (`AdCampaignTable`, `AlertToggle`, `VoucherTab`) | not planned |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| PRs 217 to 219 were merged within half an hour. The release job takes the newest `main`, so one run released nothing and was green, and the next released the services without the apps and its e2e was red | rule: wait for the release of a PR before the next merge, when an app and its services change together | here; the skill `wave-build` if it happens again |
| A manifest title without the prefix of its scenario passes until the change is archived | dropped: `parts.py repo` after the archive finds it | none |
