## ADDED Requirements

### Requirement: The AI review summary shows its sentiment in Vietnamese

`AiReviewSummary` SHALL show the sentiment of the summary as a Vietnamese label, with a different colour for each value. It SHALL
show no label for an unspecified sentiment or a value that the app does not know.

#### Scenario: Every sentiment has a Vietnamese label

- **WHEN** the summary is positive, mixed, neutral or negative
- **THEN** the label is "Tích cực", "Trái chiều", "Trung lập" or "Tiêu cực", each in its own colour
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `has a Vietnamese label for every value of the contract`

#### Scenario: An unknown sentiment has no label

- **WHEN** the summary has no sentiment, or one that this build does not know
- **THEN** the card shows no sentiment label
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `shows no label without a sentiment or for a value it does not know`
