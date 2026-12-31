## ADDED Requirements

### Requirement: Free-text search and suggestions match without accents

The lexical search and `Suggest` SHALL match the title, and the lexical search also the description, both as written and
with Vietnamese accents and the letter `đ` folded to ASCII, whether the query carries accents or not. A title that holds
the query as written SHALL rank before an otherwise equal title that matches only after folding. On an index created
before the folded fields, search and suggestions SHALL keep matching the text as written and SHALL NOT fail.

#### Scenario: A buyer who types without accents finds an accented listing
- **GIVEN** a published listing whose title has Vietnamese accents
- **WHEN** a buyer types that title without accents in the search bar and submits it
- **THEN** the search bar suggests the title and the search page shows the listing
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_MatchesWithoutAccents`, `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Suggest_MatchesWithoutAccents`

#### Scenario: The letter đ is folded
- **GIVEN** a published listing titled 'Áo đỏ'
- **WHEN** a buyer searches for 'do'
- **THEN** the listing is among the hits
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_MatchesWithoutAccents`

#### Scenario: The exact word ranks before a word of another tone
- **GIVEN** published listings titled 'Bàn gỗ' and 'Bán gỗ'
- **WHEN** a buyer searches for 'bàn', and then for 'bán'
- **THEN** the first search returns 'Bàn gỗ' first and the second returns 'Bán gỗ' first
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_ExactAccentsRankFirst`

#### Scenario: An index without the folded fields still answers
- **GIVEN** an index created before this change that holds a listing titled 'Điện thoại'
- **WHEN** a buyer searches for 'điện thoại' and asks for suggestions for 'điện th'
- **THEN** both return the listing and neither call fails
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_IndexWithoutFoldedFieldsKeepsWorking`
