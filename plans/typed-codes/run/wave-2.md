# Wave 2 of typed codes

Built 2026-12-31 on top of wave 1. The logistics service (L1, L2) was built in the same run and has its own branch, `feat/logistics-service`.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| C4b growth and identity | typed-flash-refusal, typed-status-codes | 3 | 3 majors: both seed scripts still sent the text KYC decision; a parameter took the partial index from the purge of share links; an e2e step used a reason that the enum does not have | Expired suspensions have the reason UNSPECIFIED; the refusal table has the audience `none` for refusals that no app shows |
| C7 eval and assistant | none, no specified behaviour changes | 1, then two minor fixes | none | The `sqlguard` test of eval checks all of `internal/` |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of the merged tree, with stores: identity, verification, promotion, referral, eval | green; nothing skipped |
| `tools/ci/parts.py repo` | green |
| CI | the push of this branch runs it and refuses a red commit |

Not run, and why: the e2e runs on `dev` after the merge. To look at there: `admin/user_enforcement`, `frontend/user_enforcement_ui`, `admin/user_team`, `admin/kyc_queue`, `admin/payout_queue`, `seller/kyc_upload`, `seller/seller_enforcement_hold`, `order/flash_buyer_limit`, `order/banned_seller_orders`, `order/cod_refund_claims`, the referral invites and the flash sale price change.

Release: `promotion` before `order`; `identity`, `verification` and `referral` together with the apps.

## Left open

| Point | Where it goes |
|---|---|
| `sqlguard` does not read columns named `verdict` or `mode` | C4c |
| Audience, trace tags and event actions of eval are still text | C4c |
| The KYC queue of admin shows an unknown status as PENDING | C6 |
| `tools/ci/parts.py` selects by changed folder, so a change to a shared list alone does not run `langfuse-setup` | not planned |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A field that a service stops reading also has callers outside the apps: seeds and e2e helpers | check: the fake server of the seed test and the e2e helper refuse the old form | `tools/seed/tests`, `e2e/unit` |
| Moving a literal to a parameter can take a partial index away without a red test | check: a plan test per partial index | `contexts/growth/referral/internal/store` |
