## 1. team-ai (D2)

- [x] 1.1 Red tests: `test_a_pointer_read_error_keeps_the_last_known_generation`, `test_a_failed_user_list_read_logs_no_user_id`, `test_similar_items_stay_on_the_last_known_generation_in_an_outage`; guard `test_an_outage_after_a_known_generation_reports_the_serving_fallback`
- [x] 1.2 Keep the last known generation, log the key kind and error type, keep the fallback label in an outage

## 2. team-eval (bug 9)

- [x] 2.1 Red tests: `TestMalformedEventIsPermanent_EO14`, `TestUnreadableEventIsPermanentAndCounted_EO14`
- [x] 2.2 Vendor `platform/events/v1`, decode with the generated types, return a permanent error, keep the metric
- [x] 2.3 Update scenario EO-14 in `eval-labeling-service`
- [x] 2.4 Create `identity.events.team-eval.dlq` in compose and gitops (7-day retention) and let the producer create it; `TestMalformedErasureIsParkedAndTheNextIsApplied_EO14`
- [ ] 2.5 Human re-approval of the locked change `eval-labeling-service` (EO-14 text), then its digest and log line in `plans/llm-eval-platform/LOCK.md`

## 3. team-search (bug 10)

- [x] 3.1 Flip the expectation on purpose: `TestSalesHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`, `TestRatingHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`, `TestListingEventHandler_MalformedStockEventReturnsError`, `TestIndexerParksMalformedStockEvent`
- [x] 3.2 Return permanent errors for the remaining validation failures

## 4. Docs

- [x] 4.1 FEATURES entries and README sections of the three units
