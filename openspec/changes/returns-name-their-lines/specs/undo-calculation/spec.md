## ADDED Requirements

### Requirement: The value of a line is fixed once

`undocalc` SHALL spread what was paid for goods over the lines of a sale by cumulative shares of their net prices, and SHALL compute an undo from stored line values without spreading again. It SHALL refuse stored values whose sum is not what was paid for goods. It SHALL spread the goods of an undo over its lines by what their units are worth, so that the parts sum to the goods of the undo. Goods SHALL be closed by units or, when goods were paid, by amount. Shipping that is due SHALL be given only when every unit of the sale counts as undone, and SHALL NOT follow goods that are closed by amount. This SHALL hold for every undo. Units that an undo takes without counting them as undone SHALL NOT be available again, SHALL NOT make the shipping due and SHALL NOT close the goods, which the amount still can.

#### Scenario: Return lines: The plan's example by lines

- **WHEN** the order of 3 x 99000 and one item of 180000 is undone by one of three units, by a goodwill refund of 20000 and by the rest with shipping due
- **THEN** the lines are worth 247188 and 149812, the first undo gives 82396, and the third 154315 and 140289 on its two lines, 294604 in all, with 32000 shipping
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestTheExampleOfThePlanByLines`

#### Scenario: Return lines: Values that do not fit the sale are refused

- **WHEN** the stored values sum to 1 less or 1 more than what was paid for goods, a line is missing, or goods were paid and every net price is 0
- **THEN** the calculation returns an error and no parts
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestStoredValuesThatDoNotFitAreRefused`

#### Scenario: Return lines: Units that do not count give no fee

- **WHEN** the unit of an order of one unit with 100000 goods and 30000 shipping is undone without counting, with shipping due, once with 60000 and once with 100000
- **THEN** each gives its amount and no shipping, only the second closes the goods, and the unit cannot be undone again
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestUnitsThatDoNotCountGiveNoFee`

#### Scenario: Return lines: Shipping follows the units and not the amount

- **WHEN** an order of two units with 200000 goods and 30000 shipping has 100000 undone by amount, and one unit and then the other are undone with shipping due; and on an equal order one unit is undone by units and the other 100000 by amount
- **THEN** the first unit gives 100000, closes the goods and gives no shipping, the second gives 0 goods and all the shipping; on the second order the goods are closed and no shipping is given
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestShippingFollowsTheUnits`
