@auth @buyer
Feature: Session revocation and trusted client context
  As a signed-in buyer
  I want revoking a session on another device to cut that device off at once
  And I want each session to show the device and IP it was created from
  So that I can trust the security page

  # identity -> outbox -> Kafka identity.events -> gateway denylist; the gateway still
  # verifies each token locally (no per-request call to identity).
  Scenario: A revoked session's token stops working
    Given a buyer who is signed in on two devices
    When the buyer revokes the other device's session from the current device
    Then the other device's token is rejected with 401 within 5 seconds
    And the other device's token is also rejected on a public route
    And the current device's token still works
    Given a registered buyer
    When the buyer logs in directly at the gateway
    Then the token's sid equals the id of a session ListSessions returns for the buyer

  @destructive
  Scenario: Revocations survive a gateway restart
    Given a buyer who is signed in on two devices
    When the buyer revokes the other device's session from the current device
    And the other device's token is rejected with 401 within 5 seconds
    And the gateway is restarted
    Then the other device's token is rejected with 401 within 20 seconds
    And the current device's token still works

  # The frontend calls the gateway server-side, so the gateway's peer is the Next.js
  # server; it forwards the browser's user agent and IP, which the gateway trusts only
  # from the frontend (TRUSTED_PROXIES).
  Scenario: A new session records device and IP
    Given a registered buyer
    When the buyer logs in through the login form
    And the buyer opens the account security page directly
    Then the newest session lists this browser's user agent and a non-empty IP
    Given a registered buyer who signed in through the login form from user agent "AgoraTest/1"
    And the Active sessions page lists the session with device "AgoraTest/1"
    When the session cookie expires and the next page load comes from user agent "AgoraTest/2"
    Then the Active sessions page lists that session with device "AgoraTest/2"
    And the Active sessions page has no entry with device "AgoraTest/1"
    And the stored session has device "AgoraTest/2", a non-empty IP and a last-seen time later than its created time
