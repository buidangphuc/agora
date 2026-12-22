@seller
Feature: A seller's wallet is reachable only by its owner (and read-only by an admin)
  Every wallet RPC (GetSellerWallet, RequestPayout, ListPayoutHistory,
  GetWalletBalance, ListLedgerEntries, RequestWalletPayout) is enforced in
  team-payment from the gateway-forwarded principal, never from the request
  seller_id: the owner may read and pay out, an admin may read but never pay
  out, any other caller is rejected.

  Scenario: A user cannot read another seller's ledger
    Given a signed-in seller
    And a signed-in buyer acting against that seller
    When the buyer requests the seller's ledger
    Then the wallet call returns 403
