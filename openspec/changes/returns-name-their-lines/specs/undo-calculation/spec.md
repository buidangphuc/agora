## ADDED Requirements

### Requirement: The value of a line is fixed once

`undocalc` SHALL spread what was paid for goods over the lines of a sale by cumulative shares of their net prices, and SHALL compute an undo from stored line values without spreading again. It SHALL refuse stored values whose sum is not what was paid for goods. It SHALL spread the goods of an undo over its lines by what their units are worth, so that the parts sum to the goods of the undo. Goods SHALL be closed by units or, when goods were paid, by amount, and shipping that is due SHALL follow that one answer. An undo that is marked as a part of its claim SHALL close nothing, whatever its amounts are, and its units SHALL NOT be available again and SHALL NOT count as undone later.

#### Scenario: Return lines: The plan's example by lines

- **WHEN** the order of 3 x 99000 and one item of 180000 is undone by one of three units, by a goodwill refund of 20000 and by the rest with shipping due
- **THEN** the lines are worth 247188 and 149812, the first undo gives 82396, and the third 154315 and 140289 on its two lines, 294604 in all, with 32000 shipping
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestTheExampleOfThePlanByLines`

#### Scenario: Return lines: Values that do not fit the sale are refused

- **WHEN** the stored values sum to 1 less or 1 more than what was paid for goods, a line is missing, or goods were paid and every net price is 0
- **THEN** the calculation returns an error and no parts
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestStoredValuesThatDoNotFitAreRefused`

#### Scenario: Return lines: A part of a claim closes nothing

- **WHEN** an order of one unit with 100000 goods and 30000 shipping gets an undo marked as a part: of the unit with 60000, of the unit with 100000, and of 100000 without units, each with shipping due
- **THEN** each gives its amount and no shipping, the goods are not closed, and the unit of the first two cannot be undone again; a later undo of the 40000 that are left in the first case closes the goods by amount
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestAPartOfAClaimClosesNothing`

#### Scenario: Return lines: Shipping follows the goods that are closed

- **WHEN** one of two units is undone with shipping due after 100000 of 200000 goods were undone by amount, and in another case after 99999
- **THEN** the first gives the other 100000 and all the shipping, the second the 100000 and no shipping
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestShippingFollowsTheClosedGoods`
