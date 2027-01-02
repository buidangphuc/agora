import { CartGroups } from "@/features/cart/CartGroups";
import { CartSelection } from "@/features/cart/CartSelection";
import { ClearCartButton } from "@/features/cart/ClearCartButton";
import { groupByShop } from "@/features/cart/domain/groupByShop";
import { CartCrossSellRow } from "@/features/recommendations/CartCrossSellRow";
import { VoucherModal } from "@/features/voucher/VoucherModal";
import { fitsShop } from "@/features/voucher/domain/offers";
import { isCheckoutEnabled } from "@/lib/flags";
import { getCartWithShopNames } from "@/lib/gateway/cart";
import {
  listMyVouchers,
  listVouchers,
  previewVoucher,
} from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Breadcrumb } from "@fe-platform/ui/adapters/Breadcrumb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

export default async function CartPage(props: {
  searchParams: Promise<SearchParams>;
}) {
  const searchParams = await props.searchParams;
  if (!getPrincipal()) redirectGuestToLogin("/cart", searchParams);
  // Evaluate the checkout kill-switch server-side; the browser only receives the
  // resolved boolean, never the flag SDK or the Flipt endpoint.
  const [cart, checkoutEnabled] = await Promise.all([
    getCartWithShopNames(),
    isCheckoutEnabled(),
  ]);

  if (cart.items.length === 0) {
    return (
      <section className="mx-auto w-full max-w-xl py-6 sm:py-10">
        <Card padded>
          <Empty
            description="Giỏ hàng của bạn đang trống"
            action={
              <Link href="/" variant="primary" size="lg">
                Tiếp tục mua sắm
              </Link>
            }
          />
        </Card>
      </section>
    );
  }

  const groups = groupByShop(cart.items);
  // One voucher per order, validated against the first shop's items (unchanged
  // contract); the server previews the discount, the browser never computes it.
  const sellerId = cart.items[0]?.sellerId ?? "";
  const rawVoucher = searchParams.voucher;
  const code = (Array.isArray(rawVoucher) ? rawVoucher[0] : rawVoucher)?.trim();
  const [preview, vouchers, mine] = await Promise.all([
    code ? previewVoucher(code, cart.subtotal, sellerId) : null,
    listVouchers(sellerId),
    listMyVouchers(),
  ]);
  const rawItems = searchParams.items;
  const initialItems = Array.isArray(rawItems) ? rawItems[0] : rawItems;
  const applied = preview?.valid ? code : undefined;
  const discount = preview?.valid ? preview.discountAmount : 0;
  return (
    <section className="space-y-6 py-4 sm:py-6 lg:pb-8">
      <div className="hidden lg:block">
        <Breadcrumb
          items={[{ label: "Trang chủ", href: "/" }, { label: "Giỏ hàng" }]}
        />
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight text-text-primary sm:text-3xl">
          Giỏ hàng ({cart.items.length} sản phẩm)
        </h1>
        <ClearCartButton />
      </div>

      <CartSelection
        lines={cart.items.map((i) => ({
          id: i.id,
          sellerId: i.sellerId,
          unitPrice: i.unitPrice,
          quantity: i.quantity,
        }))}
        initialItems={initialItems}
        checkoutEnabled={checkoutEnabled}
        discount={discount}
        voucherCode={applied}
        bundleDiscount={cart.bundleDiscountTotal}
      >
        <CartGroups
          groups={groups}
          goneItemId={[searchParams.gone].flat()[0]}
        />
        <VoucherModal
          vouchers={vouchers}
          myVouchers={
            mine.ok ? mine.vouchers.filter((v) => fitsShop(v, sellerId)) : []
          }
          subtotal={cart.subtotal}
          sellerId={sellerId}
          appliedCode={applied}
          appliedDiscount={discount}
        />
      </CartSelection>
      <CartCrossSellRow lines={cart.items} />
    </section>
  );
}
