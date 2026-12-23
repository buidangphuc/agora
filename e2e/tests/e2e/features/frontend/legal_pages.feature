@buyer @legal_pages
Feature: Legal pages and footer (change frontend-legal-pages)
  Seven public static Vietnamese legal pages and a consumer footer that links them and carries the
  operator placeholder block. Every page check is anonymous: no session cookie, no redirect.

  Scenario: All seven slugs resolve
    When an anonymous visitor requests each of the seven legal slugs
    Then each response is 200
    And the sitemap contains exactly those 7 legal URLs
