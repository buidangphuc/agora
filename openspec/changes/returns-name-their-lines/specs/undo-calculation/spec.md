## ADDED Requirements

### Requirement: The value of a line is fixed once

`undocalc` SHALL spread what was paid for goods over the lines of a sale by cumulative shares of their net prices, and SHALL compute an undo from stored line values without spreading again. It SHALL refuse stored values whose sum is not what was paid for goods. It SHALL spread the goods of an undo over its lines by what their units are worth, so that the parts sum to the goods of the undo. Units that are used up but do not count as undone SHALL NOT be available again and SHALL NOT let a part close.

#### Scenario: Return lines: The plan's example by lines

- **WHEN** the order of 3 x 99000 and one item of 180000 is undone by one of three units, by a goodwill refund of 20000 and by the rest with shipping due
- **THEN** the lines are worth 247188 and 149812, the first undo gives 82396, and the third 154315 and 140289 on its two lines, 294604 in all, with 32000 shipping
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestTheExampleOfThePlanByLines`

#### Scenario: Return lines: Values that do not fit the sale are refused

- **WHEN** the stored values sum to 1 less or 1 more than what was paid for goods, a line is missing, or goods were paid and every net price is 0
- **THEN** the calculation returns an error and no parts
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestStoredValuesThatDoNotFitAreRefused`

#### Scenario: Return lines: Units that do not count close nothing

- **WHEN** the last unit of an order is undone with a limit below its value and does not count, with shipping due
- **THEN** it gives the limit and no shipping, the goods are not closed, and the same unit cannot be undone again
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestUnitsThatDoNotCountCloseNothing`
