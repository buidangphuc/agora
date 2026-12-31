# Wave 2 of money-flows: the undo (M2)

Branch `feat/undo-record`. Built 2026-12-31. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| The contract | `undo-contract` | 1, approved with 1 minor finding | none | none |
| `payment` books an undo | `undo-booking` | 1, approved with 4 minor findings; then 3 rounds after the integration review | 1 major in the integration review | the value undone according to `order` is stored with a refund, so that a direct refund which `order` had not seen counts |
| `order` writes the undo, cash states, apps | `undo-record` | 1, approved with 5 minor findings; then 3 rounds after the integration review | 3 majors in the integration review | `goods_paid` and `shipping_paid` are generated columns; `CloseCashClaim` is gated at the edge |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check UNIT=contexts/ordering/order`, `make check UNIT=contexts/payment/payment` | green on the merged branch |
| `go test ./edge/gateway/... ./contracts/...` | green |
| `npm run check` | web, seller 1296, buyer 2673, admin 1596 pass |
| `tools/ci/parts.py repo` | green |
| Random series across the seam of `order` and `payment` | 60,000 seeds pass, without unseen direct refunds |

Not run, and why: e2e runs on `dev` after the merge. The features are named in task 9.3 of `undo-record`.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A claim lost its shipping part when a direct refund had used up the goods: 197000 came back where 229000 was left | the integration review | the lane review | the scenario existed, but its only test had no shipping fee |
| The voucher and the commission of an undo overlapped with a direct refund that `order` had not seen yet | the integration review | the lane review of `undo-booking` | each lane was reviewed against its own design, and the design named only the case that empties the payment |
| An order placed by the image before the release could never be cancelled | the integration review | the design review | the migration filled the new columns once and trusted one writer |
| The image before the release cannot run on the new schema, and the proposal promised a rollback | the integration review | the design review | nobody compared the proposal with `docs/runbooks/rollback.md` |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Two approved halves still had four majors at their seam | every later step of this plan gets a review of the merged branch by lens, with a second agent that tries to refute each finding | this record |
| A column that is computed from other columns is a generated column | used in migration 0006 | `contexts/ordering/migrations/order/0006_order_undos.up.sql` |

## Open

- `ordering` cannot be rolled back across this release (owner, 2026-12-31: no way back is needed). A fault is fixed forward in `dev`, where the data of `order` and `payment` is reset on the owner's word.
- The buyer notice names the claimed amount and not the value of the undo when a claim was cut. Notices read the undo in M3 or M5.
- An undo of value 0, a parked undo beside an unseen direct refund, and the voucher of unseen shipping can leave part of a voucher or commission with the wrong side until the next refund. Reconciliation does not report it. M4 closes it.
