# hidden-review-exclusion Specification

## Purpose
Featurestore popularity and ALS datasets exclude reviews that an admin hid as of the build's AS_OF time.

## Requirements

### Requirement: ALS interactions ignore hidden reviews

`als_interactions@v4` SHALL count consented activity only (capability `recommendations`) and SHALL NOT produce the review weight (+2.0 for rating >= 4, -2.0 for rating <= 2) for a `review_created` fact whose review is hidden as of `$as_of` ("A review is hidden while its latest moderation fact is a hide"). The exclusion SHALL be applied before the per-(user, listing) latest-review selection.

#### Scenario: Hidden review exclusion: a hidden positive review adds no ALS weight
- **WHEN** consented user u1 has a `review_created` fact R1 (rating 5) on L1 and no other signal on L1, R1 has a `review_hidden` fact before AS_OF, and `als_interactions@v4` is built
- **THEN** the dataset has no (u1, L1) row
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_als_hidden_review_adds_no_weight`

#### Scenario: Hidden review exclusion: a hidden negative review no longer lowers a weight
- **WHEN** consented user u1 has 2 `view` events (weight 2.0) and a hidden `review_created` R1 (rating 1) on L1, and `als_interactions@v4` is built
- **THEN** the (u1, L1) row has `weight` 2.0 and `interactions` 2 (the same row as without R1)
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_als_hidden_negative_review_not_subtracted`

#### Scenario: Hidden review exclusion: a visible earlier review of the same listing still counts
- **WHEN** consented user u1 has visible review R1 (rating 5, earlier) and hidden review R2 (rating 1, later) on L1, and `als_interactions@v4` is built
- **THEN** the (u1, L1) row has `weight` 2.0 and `interactions` 1
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_als_visible_sibling_review_counts`

#### Scenario: Hidden review exclusion: a hide recorded after AS_OF is not applied to a dataset
- **WHEN** the `review_hidden` fact for R1 has `ingested_at` after AS_OF and `als_interactions@v4` is built as of AS_OF
- **THEN** the (u1, L1) row still carries the review weight 2.0, and the manifest `definition_sha256` equals the v4 definition hash
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_als_hide_after_as_of_not_applied`

#### Scenario: Hidden review exclusion: v3 keeps the consent filter
- **WHEN** user u2 has no personalization consent and a visible review on L1, and `als_interactions@v4` is built
- **THEN** `als_interactions@v4` has no row for u2
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_als_keeps_consent_filter`

### Requirement: Item popularity counts visible reviews only

`item_popularity@v3` SHALL compute `review_count` and `avg_rating` from `review_created` facts whose review is not hidden as of `$as_of`. A hidden review SHALL change no other column.

#### Scenario: Hidden review exclusion: a hidden review leaves review_count and avg_rating
- **WHEN** listing L1 has `review_created` facts R1 (rating 5) and R2 (rating 1), and a `review_hidden` fact for R2 occurred before AS_OF, and `item_popularity@v3` is computed
- **THEN** the L1 row has `review_count` 1 and `avg_rating` 5.0
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_popularity_excludes_hidden_review`

#### Scenario: Hidden review exclusion: a listing whose only review is hidden has no rating
- **WHEN** listing L1 has one `review_created` fact R1 and a `review_hidden` fact for R1 before AS_OF, plus 2 view events, and `item_popularity@v3` is computed
- **THEN** the L1 row has `review_count` 0, `avg_rating` NULL and `views_7d` 2
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_popularity_only_review_hidden`

#### Scenario: Hidden review exclusion: a hide recorded after AS_OF is not applied
- **WHEN** a `review_hidden` fact for R2 has `ingested_at` after AS_OF and `item_popularity@v3` is computed as of AS_OF
- **THEN** the L1 row still has `review_count` 2 and `avg_rating` 3.0 (ratings 5 and 1)
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_popularity_hide_after_as_of_not_applied`

#### Scenario: Hidden review exclusion: a review_hidden for an unknown review id changes nothing
- **WHEN** a `review_hidden` fact carries a `review_id` that matches no `review_created` fact and `item_popularity@v3` is computed
- **THEN** `item_popularity@v3` returns the same `review_count` and `avg_rating` for every listing as without that fact, and the job exits 0
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_popularity_unknown_review_id_ignored`

#### Scenario: Hidden review exclusion: a review without a review id is still counted
- **WHEN** a legacy `review_created` fact has NULL `review_id`, its listing has a `review_hidden` fact for another review id, and `item_popularity@v3` is computed (also on an export with no `review_id` column)
- **THEN** that legacy review is still counted in `review_count` (never excluded, accepted limitation)
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_old_export_without_review_id_still_loads`

#### Scenario: Hidden review exclusion: a hide changes no other column
- **WHEN** `item_popularity@v3` is computed on inputs containing views, clicks, add-to-carts, impressions, favourites and a review, and again after that review is hidden
- **THEN** `views_7d`, `clicks_7d`, `add_to_cart_7d`, `favorites_current` and `ctr_7d` do not change for any listing
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_popularity_non_review_columns_ignore_the_hide`

### Requirement: Definitions that count hidden reviews are deleted

The registry SHALL hold no definition that counts a hidden review or that leaves out a review shown again. A locked definition SHALL NOT change without a new version:
the drift check SHALL fail when a locked file is edited.

#### Scenario: Hidden review exclusion: definitions that count hidden reviews are gone
- **WHEN** the registry is loaded and `check_lock` runs
- **THEN** `item_popularity` has only version 3 and `als_interactions` only version 4, both with a lock entry, and the lock file has no entry without a definition
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_each_definition_has_one_locked_version`

#### Scenario: Hidden review exclusion: editing a locked file fails with drift
- **WHEN** `registry/sql/item_popularity_v3.sql` is modified without a version bump and the job starts
- **THEN** the job exits 4 with "definition changed without a version bump"
- **VERIFIED BY**: featurestore `tests/test_hidden_review_exclusion.py::test_editing_locked_view_exits_4`

### Requirement: A review is hidden while its latest moderation fact is a hide
`als_interactions@v4` and `item_popularity@v3` SHALL leave out a review only when the latest `review_hidden` or `review_unhidden` fact with its `review_id`, among the facts visible as of `$as_of`, is a `review_hidden`. On equal times the review SHALL stay hidden.

#### Scenario: A review that was shown again counts
- **WHEN** a review is hidden and shown again before AS_OF
- **THEN** it counts in `review_count`, `avg_rating` and the ALS weight as if it was never hidden
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_a_review_shown_again_counts`

#### Scenario: A second hide leaves the review out again
- **WHEN** a review is hidden, shown and hidden again before AS_OF
- **THEN** it counts in neither definition
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_a_second_hide_excludes_again`

#### Scenario: AS_OF between two actions uses the earlier one
- **WHEN** AS_OF lies between the hide and the unhide of a review, or between the unhide and a second hide
- **THEN** the first build leaves the review out, and the second counts it
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_as_of_between_two_actions`, `test_as_of_after_the_show_and_before_the_second_hide`

#### Scenario: An unhide without a valid order keeps the review hidden
- **WHEN** the hide and the unhide of a review carry the same time, or the unhide names an unknown review
- **THEN** the review with equal times is left out, and the unknown id changes nothing
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_equal_times_stay_hidden_and_unknown_ids_are_ignored`
