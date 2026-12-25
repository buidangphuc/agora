## ADDED Requirements

### Requirement: Prohibited terms match whole words

The local prohibited-term list SHALL match a term only as whole words. Spaces and punctuation between the words, case, and the place of the
tone mark (`túy`, `tuý`) SHALL NOT matter. Accents SHALL count, except when the matching words, or the listed term, are typed without any.

#### Scenario: Auto-screen: An ordinary phrase is no prohibited term
- **WHEN** the text has "dịch vụ khi mua", "Thuốc làm trắng răng", "chat camera" or "siêu chất, cam kết"
- **THEN** no term of the default list matches
- **VERIFIED BY**: `contexts/catalog/listing/internal/screen/screen_test.go` `TestOrdinaryPhrasesDoNotMatch`

#### Scenario: Auto-screen: Spaces and punctuation do not hide a term
- **WHEN** the text has "Ma  túy", "ma tuý", "thuốc-lá" or "vu khi"
- **THEN** the terms `ma túy`, `thuốc lá` and `vũ khí` match
- **VERIFIED BY**: `contexts/catalog/listing/internal/screen/screen_test.go` `TestTermsMatchAcrossSpacesPunctuationAndTonePlacement`

#### Scenario: Auto-screen: A term listed without accents matches every accent
- **WHEN** the terms file has `vu khi` and the text has "vũ khí"
- **THEN** the term matches
- **VERIFIED BY**: `contexts/catalog/listing/internal/screen/screen_test.go` `TestATermListedWithoutAccentsMatchesEveryAccent`
