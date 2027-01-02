# Wave 7 of money-flows: disputes (M7)

Branch `feat/dispute-holds`, built on `feat/return-lines` (M6). Built 2027-01-01 to 2027-01-02. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| Contract, events, words | `dispute-contract` | 1, approved with 3 minor findings | none | none that stayed |
| `payment` | `cash-debts` | 1, approved with 4 minor findings | none | a correction to no cash leaves an open debt, which the nightly rule reports |
| `engagement` | `disputes-hold-first` | 2 | 2 majors, both missing tests | none that stayed |
| `notification`, alerts | `notices-of-disputes`, `disputes-in-apps` | 1, approved with 1 minor finding | none | none |
| Buyer and seller | `disputes-in-apps` | 1, approved with 3 minor findings | none | the figures of the wallet card use one money format |
| Admin | `disputes-in-apps` | 1, approved with 3 minor findings | none | none |
| e2e | `disputes-in-apps` | 1 round of fixes for 5 findings | 1 major | none |
| `order`, base | `dispute-holds-in-order` | 1, approved with 3 minor findings | none | built in the form "After M6" at once |
| `order`, rulings | `dispute-holds-in-order` | approved after 3 minor findings | none | none that stayed |
| `order`, queue and gateway | `dispute-holds-in-order` | 2 | 2 majors, both missing tests | the gauge reads `order_dispute_holds_open_key` |
| Removals, manifests | `disputes-removals` | 2 | 1 major, a weakened test | none that stayed |
| The merged branch | all | 6 lenses, 1 round of fixes | 2 majors, 8 minors, 2 more refuted | see "Open" |

The specifications were attacked before the build: 40 findings of five reviewers, all handled. Nine questions and one later one went to the owner.

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `order`, `payment`, `engagement`, `notification`, `gateway` | green |
| `make check` of `analytics` | green after the removals; no code of it changed later |
| `go test` of `contracts` and `packages/go` | green |
| `npm run check` of `packages/web` and the buyer, seller and admin app | green; 2,273, 2,735, 1,447 and 1,960 tests |
| `next build` of the buyer, seller and admin app | green |
| `pytest e2e/unit` | 90 passed |
| `pytest --collect-only`, `tools/ci/parts.py repo` | green, 227 scenarios collected |
| e2e on `dev`, 2027-01-02, `main` at `e75962276`, the 13 features of M7 | 20 passed, 0 failed, 0 skipped, first run |

Section 6 of the design of `disputes-in-apps` names the features. The new screens of the buyer, the seller and the staff were looked at on `dev` at desktop width, and their amounts and sentences are right. Not looked at: phone width.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| The card of a disputed rejected return said that nothing more is due | the lens "people" of the merged branch | the word tests of the contract lane | they built the card with amounts that `order` never sends for a rejected claim |
| A date to dispute was shown for a return that cannot be disputed | two lenses of the merged branch | the specification | the limit of an award came into the rule of disputes and not into the deadline |
| A test of a service principal was changed to a buyer and stayed green | the review of the removals | the builder | its report did not list the changed test |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A word test takes its card from what the service really answers | later steps build it from the golden files | this record |
| A lane that needs code of another step is built on that step's branch, once its review is done | no waiting for `main`; the branch is merged again at the end | this record |

## Open

- M6 and M8 are merged to `main` first, so this branch took both in. The migration of `payment` is `0014_cash_debts`, after `0012_seller_money` and `0013_payout_states` of M8. A pending payout must cover a cash debt at its approval, a payout that was approved before the ruling goes out with the mark `money_short`, and `/admin/wallets` names the part of the held money that waits for a ruling.
- `notification` and `payment` go out before `order`, and `order` before `engagement` and the apps. The whole step is one release.
- A ruling that waits sits in `engagement.events.order.dlq` for 7 days. `DisputeTooOld` fires before they end and the runbook says what to do; there is no automatic retry and no staff action that sends a ruling again.
- Done in `cash-debt-follow-ups`: a cash debt ends by itself when its undo is corrected to no cash; the texts about a release speak of the hold of the order only; the buyer's button after a refund without goods asks for more money.
- After a lost dispute, `dispute_again_until` can keep an order unreleased for up to 7 days although the other return's own dispute is already settled: the release condition does not ask `SettledSince`. Accepted for now.
