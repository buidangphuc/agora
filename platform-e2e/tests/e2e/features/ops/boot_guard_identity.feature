@auth
Feature: identity refuses the development signing key outside local
  As an operator
  I want identity to refuse to boot in production with the committed development key
  So that tokens signed by a publicly known key can never be issued in production

  # Black box: the real identity image is run with `docker run --rm` on the stack
  # network (it opens Postgres before the signing-key guard), with the compose env.
  Scenario: identity refuses the development signing key in production
    When the identity image is started with ENV=production and the development signing key from the local compose file
    Then the process exits non-zero and its log names the signing key
