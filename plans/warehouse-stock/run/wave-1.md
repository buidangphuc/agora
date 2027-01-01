# Wave 1 of warehouse-stock

PR: see the branch `feat/cash-sales`. Built 2027-01-01. All four packages of the plan.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| History of stock | `stock-history` | 1 | none of its own; see the next row | The start of a sold-out run is read from `stock_facts` |
| Report of the seller | `seller-stock-report` | 1 | Major: listings without a recent event were missing from the card without a hint | `server resend` of `listing` in the rollout; a unit first seen without stock says "trước" |
| Cash sales | `cash-sales-in-the-warehouse` | 2 | Major: clicks, experiments and the consent of the buyer were judged by the completion. Major: release order and rollback were described wrongly. Blocker in round 2: a pinned comment of the contract was changed | `placed_at`, `ordered_at` and `user_activity@v4` after a decision of the owner |
| Sales beside the stock | `seller-stock-sales` | 2 | none | Days of cover count only sales since the unit is known |

Reviewers: `feature-reviewer`, `auth-scope-reviewer`, `contract-boundary-reviewer`, `privacy-reviewer`.

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `order`, real stores | pass |
| `make check` of `analytics`, real stores | pass |
| `make check` of `edge/gateway` | pass, before step M5 was merged into the branch |
| `go test -count=1 ./contracts/...` | pass |
| featurestore | 167 pass |
| recsys `test-host`, two-tower pipeline, `make eval` | pass |
| forecast | 67 pass |
| `apps/seller`: `npm run check`, `npm run build` | 1380 pass; build pass |
| `parts.py repo` | pass |
| p95 of `GetStockReport`, 1,000 units, 100,000 facts of the seller, 20,000 order lines | 0.3 to 0.45 s on a quiet machine, 1.7 s on a loaded one; limit 2 s |

Not run, and why:

- e2e: it runs on `dev` after the merge. New: `seller/stock_report.feature`, `Cash sales: A completed cash order counts for the seller` in `analytics/net_order_facts.feature`.
- The card was not looked at in a browser.

After the merge:

1. Run `server resend` of `listing` once on `dev`; without it listings that nobody changed are not on the card.
2. Compare `stock_current` of three listings with their product pages.
3. `contexts/ai/recsys/.env.example` still names `user_activity/v3`; a guard hook refuses the edit to agents.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A test of the contract was red after a changed comment | review round 2 | `go test` after the change | Go answered from its cache: the test reads the `.proto` files at run time, which the cache does not see |
| The spec said that step M5 does not touch `analytics` | reading its specs | the comparison of the "Touches" lists | It was made from the summary of the other plan and not from its changes |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Tests of `contracts` need `-count=1` | rule | `.claude/skills/wave-build/RULES.md` |
| Two builders in one worktree ran the mutation scripts of each other | dropped: the skill already asks for one worktree per lane | - |
| The rules of a phase were read only after the build had begun | dropped: `AGENTS.md` section 9c already says to read them first | - |
