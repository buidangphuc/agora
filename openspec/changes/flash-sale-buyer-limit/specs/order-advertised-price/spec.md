## ADDED Requirements

### Requirement: Checkout refuses more flash units than the buyer may buy

Before anything is held, preview and checkout SHALL add up the selected flash-priced lines of one campaign, variants included. More than `buyer_remaining` SHALL be refused with `FAILED_PRECONDITION`, reason `FLASH_BUYER_LIMIT` and the metadata `allowed`; the cart price SHALL stay. A price change of any line SHALL be reported first. `order` SHALL send the buyer in `ReserveFlashSaleStock`, and a hold refused with `buyer_limit` SHALL end in the same refusal, without `allowed`, with every hold of the attempt released.

#### Scenario: Flash buyer limit: Two variants of one listing are added up
- **WHEN** a buyer who can still buy 2 units checks out 2 units of one variant and 1 of another at the sale price
- **THEN** the checkout is refused with `allowed` 2, no reserve is sent, no saga is left open and the cart prices are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestTwoVariantsOfOneListingAreAddedUp`

#### Scenario: Flash buyer limit: A race at the hold ends in the same refusal
- **WHEN** the reserve is refused with `buyer_limit`
- **THEN** the checkout is refused with the same error, the stock is released and the cart price is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestARaceAtTheHoldEndsInTheSameRefusal`

#### Scenario: Flash buyer limit: The hold names the buyer
- **WHEN** a buyer checks out a flash-priced line
- **THEN** `ReserveFlashSaleStock` carries the id of the buyer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestTheHoldNamesTheBuyer`

#### Scenario: Flash buyer limit: The refusal carries the reason and the number
- **WHEN** a checkout is refused because 2 units are allowed
- **THEN** the caller gets `FAILED_PRECONDITION` with reason `FLASH_BUYER_LIMIT`, domain `order` and metadata `allowed` = `2`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/flash_buyer_limit_test.go` `TestTheBuyerLimitRefusalCarriesTheNumber`

#### Scenario: Flash buyer limit: The limit holds from the cart to the cancel
- **WHEN** a sale has limit 2, a buyer tries to order 3 units, then orders 2, then adds the listing again, and then cancels the order
- **THEN** 3 units are refused, 2 are sold at the sale price, the next line has the regular price, and after the cancel the sale price is offered again
- **VERIFIED BY**: `e2e/tests/e2e/features/order/flash_buyer_limit.feature` `Flash buyer limit: The limit holds from the cart to the cancel`
