## ADDED Requirements

### Requirement: Buyers replace a forgotten password through a mailed link

The login page SHALL link to `/forgot-password`, which asks for the username and always shows the same confirmation. The mailed link SHALL open `/reset-password`, which SHALL read the token from the URL fragment, remove the fragment before anything else runs, and post it with the new password. A successful reset SHALL lead to the login page without signing in.

#### Scenario: Password reset: A buyer sets a new password from the mailed link
- **WHEN** a buyer with a confirmed address, two sessions and an unused hand-off code asks for a link in the browser, opens it and sets a new password
- **THEN** the address bar holds no token, the login page is open without a session, both sessions are refused at refresh and at the gateway, the hand-off code and the old password are refused, the new password signs in, and the link is refused the second time
