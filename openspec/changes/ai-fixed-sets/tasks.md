## 1. Contract

- [x] 1.1 Red tests: `ReviewSentiment` and `review_sentiment`, the old field deprecated
- [x] 1.2 `ai.proto`; the shared lists `categories.json`, `recommendation-tiers.json` and `ga4-event-names.json` with a test on each side

## 2. ai

- [x] 2.1 Red tests, then one accent remover with the letter đ
- [x] 2.2 Red tests, then review aspects by whole words
- [x] 2.3 Red tests, then Magic Listing with the categories of `listing`; the tag classifier names no category that does not exist
- [x] 2.4 Red tests, then unknown models and guard features reject the attachment
- [x] 2.5 Red tests, then `promote` and `explore` respect the official tags
- [x] 2.6 The sentiment as an enum

## 3. analytics

- [x] 3.1 Red tests, then the fallback share by tier
- [x] 3.2 Red tests, then the GA4 names from one map

## 4. listing

- [x] 4.1 Red tests, then prohibited terms as whole words

## 5. buyer

- [x] 5.1 Red tests, then the Vietnamese sentiment label

## 6. Specs and docs

- [x] 6.1 Deltas, FEATURES.yaml, READMEs, usage and the tag classifier page
- [x] 6.2 `openspec validate --strict` and `spec_sync.py --strict`

## 7. Verification

- [ ] 7.1 The suites of the changed units with real stores and the local gate
- [ ] 7.2 On a feature env: `ai/magic_listing.feature` and `recommendations/experiment_arms.feature`
