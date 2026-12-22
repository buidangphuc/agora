@admin @auth
Feature: Admin and login URLs do not leak through referrers or analytics (frontend-referrer-hygiene)
  Admin URLs carry emails and ids in the query. They must not reach third parties through the
  Referer header, GA4 page_location / page_referrer, or a guest returnUrl.

  Scenario: Referrer hygiene: every response carries the policy header
    When the storefront is requested at "/", "/login" and "/admin/audit" without following redirects
    Then every response has the header Referrer-Policy "strict-origin-when-cross-origin"
    And every response still has a Content-Security-Policy header

  Scenario: Referrer hygiene: no admin query reaches a cross-origin request header
    Given an admin is logged in
    When the admin opens "/admin/audit?target_id=u-1" and the page issues a cross-origin request
    Then the cross-origin request was observed
    And that request carries no Referer header
    When the admin opens "/" and the page issues a cross-origin request
    Then the cross-origin request was observed
    And that request carries a Referer header that is only the site origin
