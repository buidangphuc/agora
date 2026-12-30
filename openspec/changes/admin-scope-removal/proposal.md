## Why

Seven areas moved to staff permissions in rounds 1 to 7. The rest still asks for the scope `admin`: the cockpit and its reports, the audit log, held referral rewards, plans, labeler accounts and the AI quality pages. So nobody but the owner can work there, and a token with `admin` stays a key that opens everything not yet moved. Step P8 of `plans/core-entities/staff.md`, the last one.

## What Changes

- New permissions in the catalogue: `insight.view`, `audit.view` (sensitive), `referral.view`, `referral.decide` (sensitive), `plan.view`. `eval.admin` and `eval.label` join it with their present names, so the owner can give them to a group.
- The gateway, `analytics`, `audit`, `identity`, `referral` and the admin app ask for them instead of `admin`. `CreateLabeler` asks for `staff.manage`.
- `/admin/cases` goes. Held rewards live at `/admin/referrals` in the area "Khuyến mãi", and every old link leads to its new page.
- The admin branch of `CreateAdCampaign`, `ListMyAdCampaigns`, `PauseAdCampaign` and `ResumeAdCampaign` goes: only the seller of the listing advertises it. The plan wanted a permission `ad.edit` here; the owner dropped it on 2026-12-30, because staff have no ad screen.
- In `ai` a user speaks for itself only: the admin exception of `ChatCopilot` and `Recommend` goes. `Recommend` keeps it for services.
- **BREAKING** The scopes `admin`, `order.admin` and `promotion.admin` are no longer given to anybody. The role `admin` stays: it marks the owner. The owner signs in again after the release.

## Capabilities

### New Capabilities
- `remaining-staff-access`: who of the staff reads insights, the audit log, plans, held rewards and the AI quality pages, and the end of the scope `admin`

### Modified Capabilities
- The requirements that named the old scopes as the present gate, or their names: see the other folders below `specs/`.

## Impact

Contract: names in the permission catalogue and comments of RPCs; no field changes. No migration. Release: every context, because `contracts/` changes; `identity` first, then the owner signs in again. A rollback of `identity` alone keeps the new names away from the owner, so all contexts of this change go back together. The audit catalogue loses `ad_campaign.admin_create` and the target `ad_campaign`, which nothing writes now; it has 42 actions. Archive `referral-review`, `account-numbers`, `customer-care-rights` and the changes they depend on before this one.

## Non-goals

- The scope `admin` of the API keys of `ai` (REST, operators only): it is a key of a machine, not a right of a person.
- The seeded account, the role `admin` and the last-owner rule.
- A staff screen for ads, or for editing plans.
- A second person for sensitive actions (P9).

## Non-functional requirements

- No new call: every check reads the token.
- A test fails when a gate for a user token names one of the three old scopes again.
- Refusals keep their codes: 401 without a principal, 403 without the permission, before any upstream call.

## Data classification

No new data. `audit.view` opens ids of staff and targets that the owner alone could read before, so it is sensitive. `insight.view` opens aggregates without ids, and the sales figures of any one seller. Neither the permission nor the person asking is logged with personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Everything not moved | Elevation: a gate forgotten on `admin` locks the owner out, or a gate removed opens it to all | One table test per service, the pinned policy map of the gateway, and a repository test for the old names |
| Audit log | Information disclosure: every team reads who did what | Own sensitive permission, confirmed when it is given |
| Held rewards | Elevation: a reader releases money | `referral.decide` apart from `referral.view`, audited first |
| Ads | Elevation: an ad for the listing of another seller without an ownership check | The branch is gone |
| Shop chat of the AI | Spoofing: a user speaks as another seller | The user id always comes from the token |
| Permission names | Elevation: a service principal carries the name | Staff permissions count only for a principal of type user |
