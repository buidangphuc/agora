## ADDED Requirements

### Requirement: The words of a parcel notice

The app SHALL write the title and body of every parcel notice from its code and parameters, with the shipping brand, the tracking code and the reason in words. The notice to a buyer whose order ended SHALL name the money that goes back only when there is money or xu. The notice to the seller SHALL name no money.

#### Scenario: Typed values: A parcel notice names the brand and the reason

- **WHEN** the app writes the notice of a handed over order and of a failed delivery
- **THEN** the first names Chuồn Chuồn and the tracking code, and the second says the reason in words, also for a reason this build does not know
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `names the shipping brand and the reason of a failed delivery`

#### Scenario: Typed values: The money sentence stands only with money or xu

- **WHEN** the app writes the notice to a buyer whose order ended, with money, xu, both or none
- **THEN** the body names what goes back, and with none it has no money sentence and is still readable
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `adds the money that goes back for %o`

#### Scenario: Typed values: The seller reads what happens to the stock

- **WHEN** the app writes the notice to the seller of a lost parcel
- **THEN** the body says that the stock is not added back and names no money
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `tells the seller what happens to the stock and no money`
