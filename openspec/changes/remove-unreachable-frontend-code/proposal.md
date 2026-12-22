## Why

The three web apps carry code that no route, layout, server action or live module uses: copies left behind when the seller and admin apps were split out of the buyer app, and buyer screens that were never mounted. It has its own tests, so it costs review and test time and hides which code is live (item C1 of `plans/agora-next/plan.md`).

## What Changes

- Delete the unused declarations and files found by a reachability check on the TypeScript program of each app. Roots are the Next.js entry files, the middleware and the config files.
- Delete the tests of the deleted code. Tests that reached live code through a deleted helper now call the live code.
- `ui-discovery`: the flash-sale section and its countdown were specified but never mounted. The requirement now states what a visitor can see: the home page shows no flash sale until a real campaign source exists.
- `flash-sale-admin`: one scenario no longer names the test of the first campaign form, which `features/campaigns` replaced.
- `seo-crawl-files`: SEO-27 no longer names the student rental page. No route serves it, and its unmounted component is deleted here.

## Capabilities

### Modified Capabilities

- `ui-discovery`, `flash-sale-admin`, `seo-crawl-files`

## Impact

`team-frontend`, `team-frontend-seller`, `team-frontend-admin`. No route, request, cookie, contract or configuration changes.

## Non-goals

These stay although no route uses them, because a live spec or an open change needs them:

- `getVariant` and `ExperimentExposure` of the buyer app (`buyer-ai-surfaces-ui`).
- `recordAssistantFeedback` of the buyer app (open change `eval-buyer-feedback`).
- `internalToGa4` of the buyer app (`loop-event-tracking`, `ga4-purchase-relay`).
- Test fixtures and `writeConsent` of the seller app, which tests of live code use.

## Non-functional requirements

- No new dependency. Type check, lint and the remaining tests of each app pass, and each app builds.

## Data classification

No data is collected, stored or sent differently.

## Threat model

- Fewer server actions are exported (`createPaymentAction`, the first `createCampaignAction`, collection and recommendation actions), so there are fewer entry points to protect.
- Authorization of the remaining actions is unchanged, and their tests stay.
