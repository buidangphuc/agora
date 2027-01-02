"""Frontend route paths (buyer Next.js App Router, :3000).

Paths are relative to BASE_URL. Dynamic segments are format templates.
"""

from __future__ import annotations

HOME = "/"
LOGIN = "/login"
REGISTER = "/register"
VERIFY_EMAIL = "/verify-email"
FORGOT_PASSWORD = "/forgot-password"
RESET_PASSWORD = "/reset-password"
SEARCH = "/search"  # ?q=&category=&minPrice=&maxPrice=&sort=
LISTING_DETAIL = "/listing/{listing_id}"
SHOP = "/shop/{shop_id}"
CART = "/cart"
CHECKOUT = "/checkout"
NOTIFICATIONS = "/notifications"
ASSISTANT = "/assistant"
ACCOUNT_ORDERS = "/account/orders"
ACCOUNT_ORDER_DETAIL = "/account/orders/{order_id}"
ACCOUNT_ADDRESSES = "/account/addresses"

# Seller area (gated: requires principal + `listing.write` scope)
SELLER = "/seller"
SELLER_PRODUCTS = "/seller/products"
SELLER_NEW = "/seller/new"
SELLER_ORDERS = "/seller/orders"
SELLER_ANALYTICS = "/seller/analytics"
SELLER_WALLET = "/seller/wallet"
SELLER_VERIFICATION = "/seller/verification"
SELLER_SHOP = "/seller/shop"
SELLER_ORDER_DETAIL = "/seller/orders/{order_id}"
SELLER_ORDER_RETURNS = "/seller/orders/{order_id}?tab=returns"

# Admin
ADMIN_COCKPIT = "/admin/cockpit"
