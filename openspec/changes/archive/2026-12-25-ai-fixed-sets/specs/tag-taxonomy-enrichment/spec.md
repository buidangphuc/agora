## ADDED Requirements

### Requirement: Curation keeps one official tag per name

`promote` SHALL refuse the whole request with 422 `unknown_tag` when a slug is neither a candidate nor an official tag, and with 409
`duplicate_tag` when a candidate has the name or a synonym of an official tag. The error SHALL name the slugs. `explore` SHALL
NOT register a candidate that has the name or a synonym of an official tag. A classification of a request without a category
SHALL name no category.

#### Scenario: An unknown slug is refused

- **WHEN** an admin promotes an explored candidate and the misspelled slug `bluetoth-5-3`
- **THEN** the call answers 422 `unknown_tag` with that slug, and neither the taxonomy nor the store changes
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_promote_refuses_a_slug_that_nobody_knows`, `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_promote_refuses_an_unknown_slug`

#### Scenario: An official tag is not offered again

- **WHEN** an admin explores two listings with "128GB", which the official tag `128gb` names
- **THEN** no candidate `bo-nho-128gb` is registered or stored
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_explore_does_not_offer_an_official_tag_again`

#### Scenario: A candidate with the name of an official tag is refused

- **WHEN** an official tag gets the name of a candidate as a synonym, and an admin then promotes the candidate
- **THEN** the call answers 409 `duplicate_tag` with its slug
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_promote_refuses_a_candidate_that_became_the_name_of_an_official_tag`

#### Scenario: A classification without a category names none

- **WHEN** a caller classifies a title without a category id
- **THEN** `category_id` of the response is empty
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_golden.py` `test_replay_matches_ai`
