@engagement
Feature: team-engagement anonymises reviews and Q&A and deletes activity data on UserErased
  A UserErased event on identity.events anonymises the author of reviews, questions and answers, keeps
  their text and ratings, clears moderation fields that name the user and deletes personal activity
  data. The event is produced to the real topic; everything is read back through gateway RPCs, the
  broker, and engagement_db where no RPC exposes the field (hide_reason, hidden_by, reports, votes).
  (change content-user-erasure)

  Scenario: A review keeps rating and text under an anonymised author
    Given a seller "S" with a listing "L"
    And a buyer "U" with a verified 4-star review "Giao nhanh" on "L"
    And a buyer "B" with a verified 5-star review "Rất tốt" on "L"
    And "B" asked "Còn hàng không?" on "L" and favourited "L"
    And the content of "B" is recorded
    When a UserErased event for "U" is consumed
    Then the review of "U" on "L" reads rating 4, comment "Giao nhanh" and author name "Người dùng đã xóa" without the id of "U"
    And the content of "B" is unchanged

  Scenario: An erased seller loses their followers
    Given a seller "S" with a listing "L"
    And a seller "S2" with a listing "L2"
    And buyers "F1", "F2" and "F3" who follow "S" and "S2"
    When a UserErased event for the seller "S" is consumed
    Then zero follows with seller "S" remain and each of "F1", "F2" and "F3" still follows only "S2"
