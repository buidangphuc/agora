# variant-options Specification

## Purpose
The options of a variant, such as colour and size, as values from a shared list: how sellers give them, how buyers filter by them, and how orders keep them.

## Requirements

### Requirement: Variant options come from one list

The system SHALL define the colours and sizes of variants only in `contracts/variant-options/options.json`: the groups `color` and
`size`, the value slugs, the Vietnamese labels, and the categories in which each value may be used. A slug SHALL be unique in its group
and match `[a-z0-9][a-z0-9-]{0,63}`.

#### Scenario: Every unit reads the same list

- **WHEN** the list is loaded by the Go units and by the web apps
- **THEN** every group of the contract enum has a group in the list, every value has a label, and every category exists in `listing`
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestListedGroupsAndValues`, `contexts/catalog/listing/internal/store/variant_options_pg_test.go` `TestVariantOptionCategoriesExist_Postgres`, `packages/web/contract/src/variant-options.test.ts` `is the file of the contract`

#### Scenario: A broken list is refused

- **WHEN** the list has a repeated slug in a group, a value without a label, or a malformed slug
- **THEN** loading it fails with an error that names the value
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestParseRefusesABrokenList`

### Requirement: A variant is described by its options

`CreateListing` and `UpdateListing` SHALL require one or two options per variant, at most one per group. An option SHALL be a listed
value of the category of the listing, or a custom text of 1 to 50 characters without control characters. `listing` SHALL store the
options, return them, send them in its events, and derive `Variant.name` from their labels and texts in the order colour, size,
joined with " / ". A name sent by the client SHALL be ignored.

#### Scenario: The options name the variant

- **WHEN** a seller creates a listing in `cat-fashion` with a variant of size `l` and colour `do` and the name "abc"
- **THEN** the stored variant and the `ListingChanged` event have both options and the name "Đỏ / L"
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_options_test.go` `TestVariantOptionsNameTheVariant`, `contexts/catalog/listing/internal/store/variant_options_pg_test.go` `TestVariantOptions_Postgres`

#### Scenario: A free text stays a custom option

- **WHEN** a seller sends the custom size " 256GB " with the colour `den` for a listing in `cat-electronics`
- **THEN** the variant has the name "Đen / 256GB" and its size option is the custom text "256GB"
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_options_test.go` `TestVariantOptionsNameTheVariant`

#### Scenario: Options outside the list are refused

- **WHEN** a seller creates or updates a listing with an unknown value, a value of another category, an unspecified group, a repeated group, a variant without options, or a custom text that is blank, longer than 50 characters or has a control character
- **THEN** the call fails with `INVALID_ARGUMENT` and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_options_test.go` `TestVariantOptionsRefused`

#### Scenario: A caller without the write scope is refused before the options are checked

- **WHEN** a user without the scope `listing.write` calls `CreateListing` with an unknown option value
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_options_test.go` `TestVariantOptionsNeedTheWriteScope`

### Requirement: Colour and size filters use only chosen options

`search` SHALL build the `color` and `size` attributes of a variant only from the listed values of its options. It SHALL NOT use the title,
the description, the variant name, the SKU code or a custom text for them. An option value that is not listed SHALL be left out with a warning in the log.

#### Scenario: A chosen colour is found and words are not

- **WHEN** a listing "Đèn bàn trang trí" with a variant of colour `do` is indexed
- **THEN** the variant has the attribute `color:do`, and the document has no other `color` or `size` attribute or tag
- **VERIFIED BY**: `contexts/catalog/search/internal/events/variant_options_test.go` `TestColourAndSizeComeFromTheOptions`, `contexts/ai/ai/tests/unit/modules/tag_classifier/test_no_colour_or_size.py` `test_words_never_give_a_colour_or_a_size`

#### Scenario: A buyer finds a pink variant and not a lamp whose name sounds like colours

- **GIVEN** a shirt with a variant of colour `hong` and a lamp titled "Đèn bàn trang trí" whose variant has the custom colour "Đen trắng"
- **WHEN** a buyer searches for both and picks "Hồng" in the colour filter
- **THEN** the filter offered no other colour, and the results show the shirt and not the lamp

#### Scenario: Custom text and unknown values never enter the filters

- **WHEN** an event has a variant with the custom colour "Đỏ" and another with a colour slug that is not on the list
- **THEN** both variants are indexed without a `color` attribute
- **VERIFIED BY**: `contexts/catalog/search/internal/events/variant_options_test.go` `TestColourAndSizeComeFromTheOptions`

#### Scenario: Colour and size do not depend on the classifier

- **WHEN** a listing event with a new colour is indexed while the classifier answers an error
- **THEN** the variant is found by the new colour and not by the old one, and keeps its stored attributes of the other groups
- **VERIFIED BY**: `contexts/catalog/search/internal/events/variant_options_test.go` `TestOptionsAreIndexedWithoutTheClassifier`, `contexts/catalog/search/internal/index/variant_options_integration_test.go` `TestIT_Options_OutageKeepsOtherGroupsOnly`

#### Scenario: Every listed value can be offered

- **WHEN** the matched listings have in-stock variants in 20 different listed colours
- **THEN** the `color` facet has 20 values
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_test.go` `TestClosedGroupsReturnEveryValue`

### Requirement: The seller picks colour and size from a list

For each variant the listing form SHALL offer one select per group with the values of the chosen category, "Không có" and "Khác". "Khác" SHALL
ask for a text and say that the filters do not use it. The form SHALL send options and no variant name.

#### Scenario: The list follows the category

- **WHEN** the seller adds a variant in `cat-fashion`, picks "Đỏ" and "L", and saves
- **THEN** the saved listing has the options `do` and `l`
- **AND** a listing in `cat-electronics` does not offer the size "L"
- **VERIFIED BY**: `apps/seller/src/features/listing/VariantOptionFields.test.tsx` `sends the picked colour and size and offers only the values of the category`, `apps/seller/src/lib/gateway/listings.test.ts` `sends variant options and no name`

#### Scenario: Other needs a text

- **WHEN** the seller picks "Khác" for the size and leaves the text empty
- **THEN** the field shows "Nhập nội dung cho mục Khác." and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/VariantOptionFields.test.tsx` `asks for the text of Khác and sends no request without it`

#### Scenario: A change of category clears values it does not have

- **WHEN** the seller changes the category from `cat-fashion` to `cat-electronics` after picking "Đỏ" and "L"
- **THEN** the colour stays "Đỏ" and the size is empty
- **VERIFIED BY**: `apps/seller/src/features/listing/VariantOptionFields.test.tsx` `clears a value that the new category does not have`

### Requirement: Buyers read the labels

The product page SHALL show the label or the custom text of each option of the selected variant under the label of its group. The
search page SHALL show the labels of the list for the values of the `color` and `size` facets and their active filters, and SHALL ignore an unknown
colour or size in the URL.

#### Scenario: The product page names the options

- **WHEN** a buyer opens a product whose selected variant has the colour `xanh-la` and the custom size "256GB"
- **THEN** the details show "Màu sắc" with "Xanh lá" and "Kích cỡ" with "256GB", and follow the selection
- **VERIFIED BY**: `apps/buyer/src/features/listing/SpecsSection.test.tsx` `shows the options of the selected variant with their labels`

#### Scenario: Filters show Vietnamese labels

- **WHEN** the search answer has the values `xanh-la` and `trang-ngoc-trai` in the `color` facet
- **THEN** the sidebar and the active filters show "Xanh lá" and "Trắng ngọc trai"
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/attributeLabels.test.ts` `reads colour and size labels from the option list`, `apps/buyer/src/features/search/FilterSidebar.test.tsx` `shows the Vietnamese label of a colour`

#### Scenario: An unknown colour in the URL is ignored

- **WHEN** a buyer opens `/search?sku.color=do,khong-co`
- **THEN** the colour `do` is sent to the gateway and `khong-co` is not
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/url.test.ts` `drops a colour or size that is not on the list`

### Requirement: The seed catalogue uses the list

The products of `tools/seed/seed_full_marketplace.py` SHALL send options that `listing` accepts and no variant names.

#### Scenario: Every seeded variant has listed options

- **WHEN** the seed catalogue is checked against `contracts/variant-options/options.json`
- **THEN** every variant has one or two options, each listed for the category of its product or a custom text of at most 50 characters
- **VERIFIED BY**: `tools/seed/tests/test_seed_variant_options.py` `test_every_seeded_variant_has_options_listing_accepts`

#### Scenario: A seeded option outside the list is reported

- **WHEN** a seeded variant has the size `l` in `cat-home`, or a custom text of 51 characters
- **THEN** the check fails and names the option
- **VERIFIED BY**: `tools/seed/tests/test_seed_variant_options.py` `test_an_option_outside_the_list_is_reported`

### Requirement: Custom variant text and SKU are screened

The listing screen SHALL read the custom option texts and SKUs of a listing, and a new one on a published listing SHALL
trigger a new screen.

#### Scenario: A listed term in a variant sends the listing to review

- **WHEN** the owner adds a custom text with a prohibited term to a published listing
- **THEN** the listing is `pending_review` with a keyword flag
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestScreenReadsCustomTextAndSKU`

#### Scenario: The AI screen reads the variant texts first

- **WHEN** a listing is screened whose variant texts, SKUs, brand text and description exceed 8,000 characters together
- **THEN** the listing is `pending_review` without a call to the AI screen, and a shorter one is sent with these texts before the description
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestAIReadsTheExtraTextsBeforeTheDescription`

#### Scenario: A custom text that is too long is refused

- **WHEN** a variant carries a custom text of 51 characters
- **THEN** the write fails with `VARIANT_TEXT_INVALID`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateRefusalsNameTheirCause`

### Requirement: Every category offers listed options

`contracts/variant-options/options.json` SHALL offer sizes for every category and colours for food.

#### Scenario: Every category has a size list

- **WHEN** the option list is read
- **THEN** each of the eight categories has a size list and food has a colour list
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestEveryCategoryHasASizeList`

#### Scenario: A value of another category is not allowed

- **WHEN** a value is checked for a category that does not list it
- **THEN** it is rejected as not listed
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestValuesDependOnTheCategory`
