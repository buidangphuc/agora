## MODIFIED Requirements

### Requirement: Facet buckets carry numbers and names

A price-range bucket SHALL carry `price_from` (inclusive) and `price_to` (exclusive), absent when unbounded; its `key` is an opaque id.
A tag bucket SHALL carry in `label` the name that the tag classifier gave the tag, and a bucket of the groups `color` and `size` the label of the
list of variant options; the slug stays the filter value. The buyer app
SHALL link `minPrice = price_from` and `maxPrice = price_to - 1` and SHALL show the label, or the slug as words when it is empty.
The facet groups of the classifier SHALL equal `contracts/testdata/facet-groups.json`, without `color` and `size`, and the app SHALL name each
of them.

#### Scenario: Typed values: The count of a price bucket is the number of its results
- **WHEN** a listing costs exactly the upper bound of the first bucket and a buyer picks that bucket
- **THEN** the results leave the listing out and their number is the count of the bucket
- **VERIFIED BY**: `contexts/catalog/search/internal/index/facets_integration_test.go` `TestIT_PriceFacetCountsFollowTheFilteredSet`, `apps/buyer/src/features/search/FilterSidebar.test.tsx` `reads the bounds of a price bucket and never its key`

#### Scenario: Typed values: A tag bucket carries its name
- **WHEN** a variant has the colour `den-nham` and the classified capacity "1 TB", and a later event finds the classifier down
- **THEN** the bucket `den-nham` has the label "Đen nhám" of the list and the bucket `1tb` the label "1 TB", before and after that event
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_FacetsCarryTheNameOfTheTaxonomy`, `contexts/catalog/search/internal/taxonomy/classifier_test.go` `TestClassify_KeepsTheNamesOfTheTags`

#### Scenario: Typed values: The filters show the names of the taxonomy
- **WHEN** a buyer opens the filters and picks a colour
- **THEN** the bucket and the active filter read the label of the response, and every facet group has a Vietnamese title
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `renders one group per dynamic facet with counts, variant groups win over a same-named tag group`, `apps/buyer/src/features/search/ActiveFilters.test.tsx` `shows one removable chip per selected tag value and a clear-all link`, `apps/buyer/src/features/search/domain/attributeLabels.contract.test.ts` `all have a Vietnamese title, and no other group has one`, `contexts/ai/ai/tests/unit/modules/tag_classifier/test_facet_groups_contract.py` `test_the_facet_groups_are_the_list_the_buyer_app_names`

#### Scenario: Typed values: A price bucket without bounds is not offered
- **WHEN** the response holds a price bucket with neither `price_from` nor `price_to`
- **THEN** the page does not offer it, because its key is not a valid source of a price
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `reads the bounds of a price bucket and never its key`
