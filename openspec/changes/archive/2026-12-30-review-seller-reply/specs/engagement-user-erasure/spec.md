## ADDED Requirements

### Requirement: Erasing a seller deletes the replies of the seller
The erasure of a user SHALL delete the review replies the user wrote as a seller. The reviews SHALL stay.

#### Scenario: The replies of an erased seller are gone
- **WHEN** a seller with replies is erased, and the erasure is delivered again
- **THEN** the replies of this seller are deleted, those of other sellers and all reviews stay, and the second erasure changes nothing
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestEraseDeletesTheRepliesOfTheSeller`

#### Scenario: A failed erasure deletes no reply
- **WHEN** the erasure fails in a later step
- **THEN** the replies are still there
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestFailedEraseKeepsTheReplies`
