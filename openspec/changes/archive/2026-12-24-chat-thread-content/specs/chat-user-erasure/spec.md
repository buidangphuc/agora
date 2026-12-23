## ADDED Requirements

### Requirement: The threads of an erased seller no longer show the product

On `identity.events/UserErased` `chat` SHALL set the listing title and the listing image key to empty on every thread whose
seller is the erased user, in the transaction that replaces the user's messages. The thread, its listing id and the
counterparty's messages SHALL stay. Threads where the erased user is the buyer SHALL keep both fields, because they are the
seller's. Opening the same thread again SHALL NOT bring them back.

#### Scenario: The product of an erased seller's threads is cleared
- **WHEN** a `UserErased` event is applied for a user who is the seller of two threads and the buyer of another, is applied again, and a buyer of the first two opens them again
- **THEN** those two threads have an empty title and an empty image key and are otherwise unchanged, the thread where the user is the buyer and the threads of other sellers keep theirs, and the second delivery changes nothing
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseClearsTheListingOfTheSellersThreads`
