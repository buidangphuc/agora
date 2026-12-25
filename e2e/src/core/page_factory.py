"""Page factory (mirrors bds `PageFactory`).

Resolves a human-readable `PageName` (used in Gherkin) to a page object, caching
one instance per scenario. Generic steps navigate/assert by name; typed call
sites use the returned object directly.
"""

from __future__ import annotations

from playwright.sync_api import Page

from src.constants import PageName
from src.core.base_page import BasePage
from src.pages import (
    AddressesPage,
    AssistantPage,
    CartPage,
    ChatPage,
    CheckoutPage,
    CockpitPage,
    FavoritesPage,
    ForgotPasswordPage,
    HomePage,
    ListingDetailPage,
    LoginPage,
    NotificationsPage,
    OrderDetailPage,
    OrdersListPage,
    RegisterPage,
    ResetPasswordPage,
    SearchPage,
    SellerAnalyticsPage,
    SellerEditListingPage,
    SellerListingsPage,
    SellerNewListingPage,
    SellerOrderDetailPage,
    SellerOrderReturnsPage,
    SellerOrdersPage,
    SellerShopPage,
    SellerVerificationPage,
    SellerWalletPage,
    ShopProfilePage,
    VerifyEmailPage,
    VouchersPage,
)

_REGISTRY: dict[PageName, type[BasePage]] = {
    PageName.HOME: HomePage,
    PageName.LOGIN: LoginPage,
    PageName.REGISTER: RegisterPage,
    PageName.VERIFY_EMAIL: VerifyEmailPage,
    PageName.FORGOT_PASSWORD: ForgotPasswordPage,
    PageName.RESET_PASSWORD: ResetPasswordPage,
    PageName.FAVORITES: FavoritesPage,
    PageName.NOTIFICATIONS: NotificationsPage,
    PageName.CHAT: ChatPage,
    PageName.ADDRESSES: AddressesPage,
    PageName.SELLER_EDIT_LISTING: SellerEditListingPage,
    PageName.SEARCH: SearchPage,
    PageName.LISTING_DETAIL: ListingDetailPage,
    PageName.SHOP_PROFILE: ShopProfilePage,
    PageName.CART: CartPage,
    PageName.CHECKOUT: CheckoutPage,
    PageName.ACCOUNT_ORDERS: OrdersListPage,
    PageName.ORDER_DETAIL: OrderDetailPage,
    PageName.VOUCHERS: VouchersPage,
    PageName.ASSISTANT: AssistantPage,
    PageName.SELLER_LISTINGS: SellerListingsPage,
    PageName.SELLER_NEW_LISTING: SellerNewListingPage,
    PageName.SELLER_ORDERS: SellerOrdersPage,
    PageName.SELLER_ANALYTICS: SellerAnalyticsPage,
    PageName.SELLER_WALLET: SellerWalletPage,
    PageName.SELLER_VERIFICATION: SellerVerificationPage,
    PageName.SELLER_SHOP: SellerShopPage,
    PageName.SELLER_ORDER_DETAIL: SellerOrderDetailPage,
    PageName.SELLER_ORDER_RETURNS: SellerOrderReturnsPage,
    PageName.ADMIN_COCKPIT: CockpitPage,
}


class PageFactory:
    def __init__(self, page: Page) -> None:
        self._page = page
        self._cache: dict[PageName, BasePage] = {}

    def get(self, name: PageName | str) -> BasePage:
        key = PageName(name) if not isinstance(name, PageName) else name
        if key not in self._cache:
            self._cache[key] = _REGISTRY[key](self._page)
        return self._cache[key]
