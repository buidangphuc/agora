@auth @labeler_role
Feature: The labeler role, CreateLabeler, the forced first-login password change and the service-only consent read
  team-identity defines the labeler role (scope eval.label), an admin creates labelers with a one-time password that
  must be replaced at first login, and team-eval reads consent through a service-only lookup
  (change eval-labeler-role, capability identity-labeler-role). CreateLabeler and GetUserConsent are called on
  team-identity over internal gRPC; login, refresh and password change go through the gateway.

  Scenario: Register with role labeler yields a buyer
    When a visitor registers with role "labeler" and the current legal versions
    Then the created account has the roles "buyer" only
    And a Login token for that account carries no "eval.label" scope

  Scenario: A labeler token carries exactly one scope
    Given a labeler who has replaced the one-time password
    When that labeler logs in with the new password
    Then the token scopes equal "eval.label"
    And the token scopes contain none of "ai:use,listing.read,search:read,admin"

  Scenario Outline: Unknown and admin role inputs still fall back to buyer
    When a visitor registers with role "<role>" and the current legal versions
    Then the created account has the roles "buyer" only

    Examples:
      | role      |
      | admin     |
      | labeler   |
      | LABELER   |
      |           |
      | moderator |

  Scenario: An admin token carries the eval scopes
    When the seeded admin logs in
    Then the token scopes include "admin,eval.label,eval.admin"

  Scenario: Buyer and seller tokens carry no eval scope
    When a buyer and a seller each log in
    Then neither token contains "eval.label" or "eval.admin"

  Scenario: A deleted admin loses every scope including the eval scopes
    Given a second admin who holds a refresh token
    When that admin account is marked deleted and the session is refreshed
    Then the refresh is refused or the new token has neither "eval.label" nor "eval.admin" and no scope at all

  Scenario: Admin creates a labeler
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the call succeeds with a non-empty user_id and one_time_password
    And ListUsers by that username returns exactly 1 user with roles "labeler" and status ACTIVE

  Scenario: The one-time password has the pinned shape
    When the "admin" principal creates two labelers in a row
    Then both one-time passwords match 22 base64url characters
    And the two one-time passwords differ

  Scenario: The one-time password is shown once and not stored in clear
    When the "admin" principal calls CreateLabeler with a fresh username
    And the admin reads that user through ListUsers and the database row
    Then no ListUsers payload or users column contains the one-time password
    And the stored credential is a hash different from the one-time password

  Scenario: The one-time password is not logged
    When the "admin" principal calls CreateLabeler with a fresh username
    Then 0 team-identity log lines since the call contain the one-time password

  Scenario Outline: A non-admin call is denied and writes no audit entry
    When the "<who>" principal calls CreateLabeler with a fresh username
    Then the call fails PERMISSION_DENIED
    And no account exists for that username and no labeler row was added
    And no labeler.create audit entry was added

    Examples:
      | who     |
      | buyer   |
      | seller  |
      | labeler |

  Scenario: Buyer is denied
    When the "buyer" principal calls CreateLabeler with a fresh username
    Then the call fails PERMISSION_DENIED
    And no account exists for that username and no labeler row was added
    And no labeler.create audit entry was added

  Scenario: Labeler is denied
    When the "labeler" principal calls CreateLabeler with a fresh username
    Then the call fails PERMISSION_DENIED
    And no account exists for that username and no labeler row was added
    And no labeler.create audit entry was added

  Scenario: A user principal is denied at the gateway route as well
    When a buyer calls the gateway route CreateLabeler with a fresh username
    Then the gateway call fails permission_denied
    And no account exists for that username and no labeler row was added

  Scenario: Anonymous CreateLabeler is unauthenticated
    When the "anonymous" principal calls CreateLabeler with a fresh username
    Then the call fails UNAUTHENTICATED
    And no account exists for that username and no labeler row was added

  Scenario: Duplicate username is rejected
    Given a labeler "dup" created by the admin
    When the "admin" principal calls CreateLabeler with the username of "dup"
    Then the call fails ALREADY_EXISTS
    And no one-time password was returned
    And "dup" still has the roles "labeler" and its one-time password still only allows ChangePassword

  Scenario: Invalid input is rejected
    When the "admin" principal calls CreateLabeler with each of "", "Bad Name", "ab"
    Then every call fails INVALID_ARGUMENT
    And no labeler row was added and no user named "Bad Name" or "ab" exists

  Scenario: Boundary username length
    When the "admin" principal calls CreateLabeler with usernames of exactly 3, 64 and 65 characters
    Then the 3 and 64 character calls succeed
    And the 65 character call fails INVALID_ARGUMENT and no such user exists

  Scenario: No terms or consent rows and no UserRegistered event
    Given a UserRegistered tap on the identity topic
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the new user has 0 legal-acceptance rows and 0 consent rows
    And 0 UserRegistered events for that user id appear within 10 seconds

  Scenario: The labeler holds no seller or buyer role
    Given a labeler who has replaced the one-time password
    When that labeler calls BecomeSeller
    Then the call is refused
    And the labeler account still has the roles "labeler"

  Scenario: Login with the one-time password signals a forced change
    Given a labeler "L" created by the admin
    When "L" logs in with the one-time password
    Then the AuthResult has must_change_password true
    And the token carries an empty scope list and no "eval.label"

  Scenario: Every other call is denied until the password is changed
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" calls ListSessions, ListMyConsents and ListUsers with the restricted token
    Then each call fails permission_denied

  Scenario: Refresh does not lift the forced change
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" refreshes the session and calls ListSessions with the refreshed token
    Then the refreshed token carries an empty scope list
    And the ListSessions call fails permission_denied
    When "L" changes the password to a valid new one
    And "L" refreshes the session again
    Then the refreshed token scopes equal "eval.label"

  Scenario: ChangePassword for another user is denied
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    And a signed-in buyer "B"
    When "L" calls ChangePassword for the user id of "B" with the correct password of "B"
    Then the ChangePassword call fails permission_denied
    And "B" can still log in with the old password
    And "L" still has the forced change flag

  Scenario: ChangePassword is allowed while a change is forced
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" changes the password to a valid new one
    Then the ChangePassword call succeeds
    And a following Login of "L" returns must_change_password false

  Scenario: The new password must differ from the one-time password
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" calls ChangePassword with the one-time password as both old and new password
    Then the ChangePassword call fails invalid_argument
    And "L" still has the forced change flag
    And the one-time password of "L" still only allows ChangePassword

  Scenario: The new password follows the existing password policy
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" calls ChangePassword with the new password "abc"
    Then the ChangePassword call fails invalid_argument
    And "L" still has the forced change flag

  Scenario: After the change the labeler gets the labeler scope
    Given a labeler "L" created by the admin
    And "L" logged in with the one-time password
    When "L" changes the password to a valid new one
    And "L" logs in with the new password
    Then the AuthResult has must_change_password false
    And the token scopes equal "eval.label"
    And logging in with the one-time password fails unauthenticated

  Scenario: Normal accounts never get the flag
    When a buyer, a seller and the seeded admin each log in
    Then each AuthResult has must_change_password false

  Scenario: A successful call writes one audit entry
    When the "admin" principal calls CreateLabeler with a fresh username
    Then team-audit holds exactly 1 labeler.create event for the new user id within 5 seconds
    And that event has target_type "user", the admin as actor and the new user id as target

  Scenario: The audit entry holds no secret
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the labeler.create event for the new user id names the role "labeler" in its metadata
    And that event contains neither the one-time password nor its hash

  @destructive
  Scenario: Audit store down refuses the creation
    Given team-audit is stopped
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the call fails UNAVAILABLE
    And no one-time password was returned
    And no account exists for that username and no labeler row was added

  Scenario: A rejected call writes no audit entry
    Given a labeler "dup" created by the admin
    And the number of labeler.create events is recorded
    When the "admin" principal calls CreateLabeler with the username of "dup"
    Then the call fails ALREADY_EXISTS
    And no new labeler.create event exists

  Scenario: Granted analytics consent is reported
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When the "service-team-eval" principal reads the ANALYTICS consent of "B"
    Then the response is granted true

  Scenario: Withdrawn consent is reported
    Given a buyer "B" who granted ANALYTICS consent and then withdrew it
    When the "service-team-eval" principal reads the ANALYTICS consent of "B"
    Then the response is granted false

  Scenario: Records with the same timestamp resolve by highest record id
    Given a buyer "B" with a granted then a withdrawn ANALYTICS record sharing one timestamp
    When the "service-team-eval" principal reads the ANALYTICS consent of "B"
    Then the response is granted false

  Scenario: Unspecified purpose is invalid
    Given a signed-in buyer "B"
    When the "service-team-eval" principal reads the UNSPECIFIED consent of "B"
    Then the consent call fails INVALID_ARGUMENT

  Scenario: No record means no consent
    Given a signed-in buyer "B"
    When the "service-team-eval" principal reads the MARKETING consent of "B"
    Then the response is granted false

  Scenario: Unknown or deleted user returns false
    Given a buyer "B" whose latest ANALYTICS consent is granted
    And the account of "B" is marked deleted
    When the "service-team-eval" principal reads the ANALYTICS consent of "B"
    And the "service-team-eval" principal reads the ANALYTICS consent of an unknown user id
    Then both consent calls succeed with granted false

  Scenario Outline: A user principal is denied GetUserConsent
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When the "<who>" principal reads the ANALYTICS consent of "B"
    Then the consent call fails PERMISSION_DENIED

    Examples:
      | who    |
      | buyer  |
      | seller |
      | admin  |

  Scenario: A service without the scope is denied
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When the "service-team-notification" principal reads the ANALYTICS consent of "B"
    Then the consent call fails PERMISSION_DENIED

  Scenario: Anonymous GetUserConsent is unauthenticated
    Given a signed-in buyer "B"
    When the "anonymous" principal reads the ANALYTICS consent of "B"
    Then the consent call fails UNAUTHENTICATED

  Scenario: A client-supplied service principal is ignored at the gateway
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When an external client claims service-team-eval in principal headers on the gateway route GetUserConsent for "B"
    Then with and without a buyer token the gateway does not route the call
    And neither response carries a granted value

  Scenario: The service-only scopes are granted to no role
    When an admin, a buyer, a seller and a labeler each hold a token
    Then none of those tokens contains "consent.read" or "eval.run"

  Scenario: eval.run is held only by service-team-ai and consent.read only by service-team-eval
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When the service principals "service-team-ai", "service-team-eval" and "service-team-notification" each read the ANALYTICS consent of "B"
    Then only "service-team-eval" is allowed and the other two get PERMISSION_DENIED

  Scenario: A service principal is recognised from metadata without a token
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When the "service-team-eval" principal reads the ANALYTICS consent of "B"
    Then the response is granted true
    And "B" holds no new session or token from that call

  @nfr
  Scenario: Record CreateLabeler and GetUserConsent p95 on the local stack
    Given a buyer "B" whose latest ANALYTICS consent is granted
    When 10 labelers are created and 20 consent lookups are made
    Then the CreateLabeler p95 and the GetUserConsent p95 are recorded in the scenario log
