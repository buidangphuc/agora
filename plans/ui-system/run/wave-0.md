# Wave 0 of ui-system

PR: see the branch `feat/ui-system-wave-0`. Built 2027-01-02.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| W0-A assistant, cart, chat | buyer-stop-harm | 2 | 2 majors: the buy button opened again before the checkout was shown; the checkout could take a combo line of the same listing | A listing with variants or without stock opens its page: `order` does not refuse it (N-54). The bubble is hidden below `lg` wherever the summary bar stands, so in checkout too |
| W0-B hearts | buyer-favourite-state | 2 | 1 major: a failed click left a made-up state that the saved ids could not correct | In a collection the hearts show the real state, because a collection can hold a listing that is not saved |
| W0-C seller | seller-stop-harm | 2 | 1 major: a gateway call without an answer was shown as a sure failure | The hand-over dialog shows no error toast either; the returns tab inside the slip is hidden in print |
| W0-D disputes | dispute-decisions-ask-first | 1 | none | The sentence for the seller says "không được nhận thêm tiền": a cash refund that the seller reported as paid counts as received after this ruling (`dispute_ruling.go`) |

## Results

| Check | Result (pass, fail, skip) | Time |
|---|---|---|
| vitest buyer | 2,776 pass | |
| vitest seller | 1,466 pass, 5 fail under four parallel runs; the 3 files alone: 87 pass | |
| vitest admin | 1,963 pass, 1 fail under four parallel runs; the file alone: 4 pass | |
| tsc and biome of the three apps | clean | |
| print rule in Chromium, one slip and a bulk page, on a static page | only the slips are left | |

Not run, and why: the e2e scenarios run on `dev` after the merge: `frontend/buyer_stop_harm`, `engagement/favourite_hearts`, `journeys/buyer_full_funnel_journey`, `seller/seller_cockpit`, `seller/return_refund_ui`, `admin/customer_care_team`. `next build` runs in the CI after the merge. No screen was looked at with a signed-in user.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A test fixed the wrong link of the assistant (`/checkout`) | the review of 2027-01-02 | the review of that change | the test repeated the code, not what the buyer wants |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| `wave.js` takes wave 0 for a missing argument | dropped: pass `"0"` | – |
| Four full vitest runs at once make tests time out | dropped: the CI runs one app at a time; rerun the red files alone | – |
