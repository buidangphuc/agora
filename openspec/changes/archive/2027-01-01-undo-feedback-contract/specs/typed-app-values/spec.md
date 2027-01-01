## ADDED Requirements

### Requirement: The reason explains a cancelled order

The web contract SHALL hold one text for every `CancelReason`, per reader and per language, and the apps SHALL explain a cancelled order with no other words; the choices a buyer picks from are not part of this.

| Reason | Buyer reads | Seller reads |
|---|---|---|
| unspecified | the order was cancelled | this order was cancelled |
| changed mind, wrong item, damaged, delivery delay, other | the stock was returned to the seller | the buyer cancelled, the stock was added back |
| payment expired | the payment time ran out | the buyer did not pay in time, the stock was added back |
| admin force fail | Agora cancelled the order | Agora cancelled the order |
| seller unavailable | the seller cannot deliver | the shop cannot deliver |
| parcel returned, lost, damaged, pickup failed | the `deliveryEndBuyer` words of the notice | the `deliveryEndSeller` words of the notice |

No text SHALL say that stock was added back for a lost or damaged parcel, a forced cancel or an unspecified reason. The note SHALL name no money and no xu; the stage of the cancel does (`undo-words`).

#### Scenario: Cancel words: every reason has its text
- **WHEN** an app asks for the text of any cancel reason in Vietnamese or English
- **THEN** both readers have a text
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `has words for every reason in %s`

#### Scenario: Cancel words: an unknown reason reads as unspecified
- **WHEN** an app asks for the text of a reason it does not know
- **THEN** it gets the text of the unspecified reason
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `has words for every reason in %s`

#### Scenario: Cancel words: lost goods are not said to be back in stock
- **WHEN** an order was cancelled because its parcel was lost or damaged
- **THEN** neither the buyer nor the seller reads that the stock was added back
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `a lost or damaged parcel does not say that stock went back`

#### Scenario: Cancel words: a parcel reason reads as its notice
- **WHEN** an order was cancelled by a parcel reason
- **THEN** each reader reads the same sentence as in the notice
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `a parcel reason reads as its notice in %s`

#### Scenario: Cancel words: the note names no money
- **WHEN** a parcel reason cancels a paid order, a cash order, a cash order with xu, a paid order with xu, and a paid order with a goodwill refund
- **THEN** the buyer note is the text of the reason alone for each of the five, without an amount and without a promise
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `names no money for any order`

## MODIFIED Requirements

### Requirement: The words of a parcel notice

The app SHALL write the title and body of every parcel notice from its code and parameters, with the shipping brand, the tracking code and the reason in words. The notice to a buyer whose order ended SHALL say what will be given back only when there is money or xu, and SHALL NOT say that it was given back. The notice to the seller SHALL name no money.

#### Scenario: Typed values: A parcel notice names the brand and the reason

- **WHEN** the app writes the notice of a handed over order and of a failed delivery
- **THEN** the first names Chuồn Chuồn and the tracking code, and the second says the reason in words, also for a reason this build does not know
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `names the shipping brand and the reason of a failed delivery`

#### Scenario: Typed values: The money sentence stands only with money or xu

- **WHEN** the app writes the notice to a buyer whose order ended, with money, xu, both or none
- **THEN** the body says "Bạn sẽ được hoàn" with what goes back, and with none it has no money sentence and is still readable
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `adds what will be given back for %o`

#### Scenario: Typed values: The seller reads what happens to the stock

- **WHEN** the app writes the notice to the seller of a lost parcel
- **THEN** the body says that the stock is not added back and names no money
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `tells the seller what happens to the stock and no money`

## REMOVED Requirements

### Requirement: A cancelled order is explained by its reason

**Reason**: It lets the page promise money from the amounts of the order. `order` says where the money of a cancel is.

**Migration**: "The reason explains a cancelled order" keeps the words of every reason; the money is in `undo-words` "Every stage has words for each reader".
