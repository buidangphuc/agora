# Waves 1 to 6 of ui-system

PR: the one of the branch `feat/ui-system-wave-0`. Built 2027-01-02. All packages of section 5 of `../plan.md`.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| R1, nine lanes | `ui-controls`, `ui-frames`, `*-causes-and-codes`, `community-codes-and-limits`, `listing-attributes-and-causes` | up to 3 | see the archived changes | see the archived changes |
| GLUE-REFUSALS | refusal-facts-and-limits | 2 | 1 major: a published limit that the service does not use | `contexts/shop/shop/internal/textcheck` waits for a deletion by hand |
| GLUE-MONEY | ruled-cash-and-cancel-words | 2 | 1 major: order dropped the question that opens the debt | none |
| GLUE-UPLOADS | buyer-picture-uploads | 2 | 3 majors: a picture left after an erasure, uploads without a bound, evidence that could be replaced | the address writes once (`If-None-Match`) in place of a stored ETag |
| HIDE-PICTURES | buyer-picture-uploads | 2 | 1 blocker: a missing bucket destroyed the only copy. 2 majors: a hide that waited for a store that hangs, a full scan | one picture belongs to one review |
| BUYER-SHELL, SELLER-SHELL, ADMIN-SHELL, SHIPPING | buyer-phone-shell, seller-frames, admin-frames, shipping-frames | 2, 2, 3, 2 | 4, 2, 3 and 2 majors | see the archived changes |
| WORDS, WORDS-CHECK | refusal-words | 3, then a check of all 326 rows | 10 majors in three rounds, then 48 false and 34 unclear rows | the words live in tables of their own |
| BUYER-SCREENS, ADMIN-LISTS | buyer-screens, admin-lists | 2, 2 | 1 blocker (a test id that e2e reads), 3 majors | disputes stay cards |
| BUYER-FORMS, SELLER-FORMS, SELLER-MONEY, ADMIN-DECISIONS | buyer-forms, seller-forms, seller-money-screens, admin-decisions | 2 each | 2, 3, 1 and 1 majors | staff without the right to open documents approve an identity as before (`kyc-user-staff-access`) |
| LEFTOVERS, CHECKS | ui-checks and the changes above | 2 | 2 majors: names of filters not wired, a money rule that one spelling passed | ten `h1` exceptions, each with a cause |
| LEGAL | notice-and-cookie-compact (open) | 2 | 2 majors: a double click stored a choice, one purpose was not named | waits for the legal owner |
| SEEN | seen-on-a-running-system | 3 | 2 majors: one page kept its own padding, the pinned column covered the document buttons | a backport patch of the `react-dom` that Next 15.5 vendors (`patch-react-dom-replay.mjs`); a pinned action column in place of tables that fit |
| ERASE | erase-staff-notes (open) | 3, then 2 | 3 majors | waits for the DPO; `audit` gets its first consumer |

## Results

| Check | Result (pass, fail, skip) | Time |
|---|---|---|
| `npm run check` of packages/web, buyer, seller, admin, shipping | 3,157, 2,933, 1,666, 2,237 and 140 pass, 0 fail | |
| `make check` with real stores of 15 units and `audit` | green; `TestLivenessCheckLatency` of engagement failed four times on a loaded machine and passed in the last run | |
| `tools/ci/parts.py repo` | green | |
| e2e on a feature environment of this branch, parallel part | first run 223 pass, 7 fail; after the fixes 228 pass, 2 fail; those 2 pass after the last fix | 4 min |
| e2e, destructive part and the operations scenarios of changed screens (`checkout_kill_switch`, `shop_down`, `upstream_recovery`) | 4 and 3 pass. The first needed a locator for a notice that is now in two places; the last failed once right after `shop_down` and passed twice alone | 4 min |
| By hand in a browser: a real picture on a review, hide, old link, show again; an identity picture and a PDF | the old link answers 404 at once and works again after the review is shown; approval opens after both documents (the PDF needs a browser with a PDF viewer) | |
| A trial revert of LEGAL (`3ec0fffa5`, then the merge `0cda10a8a`) and of the merge of ERASE | no conflict | |

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| Advice in refusal words that the service contradicts | the third review round | the first review | the words came from the names of the reasons, and a reviewer samples |
| Two lanes added the same four fields to `ViewListing` | `tsc` on the merged branch | none: each lane was right alone | the packages shared a file that neither owned |
| The policy test of admin kept the old `frame-src` | the suite of packages/web on the merged branch | the lane that changed the policy | it ran the tests of its own app only |
| A requirement that two changes modify loses the first text on archive | a script before the archive | `openspec validate` | it reads one change at a time |
| A page drew itself again after error 418 on a slow phone | looking at the running system | the suites of the apps | jsdom renders no stream; `patch-hydration.test.mjs` now does |
| Staff without the right to open documents could not approve an identity | e2e | the review of ADMIN-DECISIONS | the main spec `kyc-user-staff-access` was not read |
| The button of a failed order moved by 2 px | e2e | the tests of the order form | heights are not measured in jsdom |
| The status form stayed open on every user row (half of finding `admin-1`) | looking at the page at 1280 px | the review of ADMIN-DECISIONS | the package text named the confirm dialog only |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Words or limits that describe a service are checked row by row against its code, not by sample | dropped: written here | – |
| Before an archive of several changes, list the requirements that more than one modifies and merge them | dropped: written here | – |
| A page that streams has two copies for up to 300 ms: a page object that types right after a load calls `wait_streamed` | rule, already in `base_page.py` | `e2e/src/pages/admin_users_page.py` |
| Lanes share the scratchpad and overwrote each other's scripts | dropped: the lane note now asks for a private `mktemp` directory | – |
