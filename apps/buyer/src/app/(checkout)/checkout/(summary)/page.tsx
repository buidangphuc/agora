import { BeginCheckoutBeacon } from "@/features/order/BeginCheckoutBeacon";
import {
  AddressStep,
  ConfirmStep,
  PaymentStep,
  ShippingStep,
} from "@/features/order/CheckoutSteps";
import { OrderSummary } from "@/features/order/OrderSummary";
import { MobilePlaceOrderButton } from "@/features/order/PlaceOrderForm";
import {
  type RawSearchParams,
  checkoutHref,
  resolveCheckout,
} from "@/features/order/domain/checkoutParams";
import { offeredMethods } from "@/features/order/domain/paymentOptions";
import type { ShippingFee } from "@/features/order/domain/shippingCopy";
import {
  buyerOrderError,
  flashLimitRefusal,
  goneLine,
} from "@/features/order/refusals";
import { isCheckoutEnabled } from "@/lib/flags";
import { listAddresses } from "@/lib/gateway/addresses";
import { getCart } from "@/lib/gateway/cart";
import {
  type ViewCheckoutPreview,
  previewCheckout,
} from "@/lib/gateway/orders";
import { listPaymentMethods } from "@/lib/gateway/payment";
import {
  type ViewVoucher,
  listMyVouchers,
  listVouchers,
} from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import { batchGetShops } from "@/lib/gateway/shops";
import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";
import { redirect } from "next/navigation";

export const dynamic = "force-dynamic";

const heading = <PageHeader app="buyer" title="Thanh toán đơn hàng" />;

export default async function CheckoutPage(props: {
  searchParams: Promise<RawSearchParams>;
}) {
  const searchParams = await props.searchParams;
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/checkout", searchParams);

  // Kill-switch: evaluated server-side. When off, render the unavailable notice
  // instead of the wizard (covers direct navigation to /checkout). The
  // authoritative block still lives in the order service's CreateOrder.
  const checkoutEnabled = await isCheckoutEnabled();
  if (!checkoutEnabled) {
    return (
      <section className="mx-auto w-full max-w-xl py-6 md:py-10">
        {heading}
        <Result
          status="info"
          title="Thanh toán tạm thời không khả dụng"
          subTitle="Chức năng thanh toán đang tạm dừng. Vui lòng thử lại sau ít phút."
          extra={
            <Link href="/cart" variant="primary">
              Quay lại giỏ hàng
            </Link>
          }
        />
      </section>
    );
  }

  const [cart, addresses, enabledMethods] = await Promise.all([
    getCart(),
    listAddresses(),
    listPaymentMethods(),
  ]);
  if (cart.items.length === 0) redirect("/cart");

  const resolved = resolveCheckout(
    searchParams,
    addresses,
    offeredMethods(enabledMethods),
  );
  if (resolved.needsRedirect) redirect(checkoutHref(resolved));

  const address = addresses.find((a) => a.id === resolved.addr);
  const shops = await batchGetShops(cart.items.map((it) => it.sellerId));
  const shopNames = Object.fromEntries(
    [...shops].map(([ownerId, s]) => [ownerId, s.name]),
  );
  const named = cart.items.map((it) => ({
    ...it,
    sellerDisplayName: shopNames[it.sellerId] ?? "",
  }));
  const items =
    resolved.items.length > 0
      ? named.filter((it) => resolved.items.includes(it.id))
      : named;
  if (items.length === 0) redirect("/cart");
  const state = {
    ...resolved,
    items: resolved.items.length > 0 ? items.map((it) => it.id) : [],
  };

  let quote: ViewCheckoutPreview;
  try {
    quote = await previewCheckout({
      addressId: state.addr,
      itemIds: state.items,
      shopVouchers: Object.entries(state.sv).map(([sellerId, code]) => ({
        sellerId,
        code,
      })),
      platformVoucherCode: state.pv,
      useXu: state.xu,
    });
  } catch (e) {
    if (orderErrorReason(e) === "CART_EMPTY") redirect("/cart");
    const gone = goneLine(e);
    if (gone) {
      return (
        <section className="mx-auto w-full max-w-xl py-6 md:py-10">
          {heading}
          <Result
            status="warning"
            title="Có sản phẩm không còn bán phân loại đã chọn"
            subTitle={buyerOrderError(e)}
            extra={
              <Link
                href={`/cart?gone=${encodeURIComponent(gone)}`}
                variant="primary"
              >
                Quay lại giỏ hàng
              </Link>
            }
          />
        </section>
      );
    }
    const limit = flashLimitRefusal(e);
    if (!limit) throw e;
    return (
      <section className="mx-auto w-full max-w-xl py-6 md:py-10">
        {heading}
        <Result
          status="warning"
          title="Vượt quá giới hạn flash sale"
          subTitle={limit}
          extra={
            <Link href="/cart" variant="primary">
              Quay lại giỏ hàng
            </Link>
          }
        />
      </section>
    );
  }

  const available: Record<string, ViewVoucher[]> = {};
  let myVouchers: ViewVoucher[] = [];
  if (state.step === "payment") {
    const own = listMyVouchers();
    await Promise.all(
      [
        ...new Set([
          ...items.map((it) => it.sellerId),
          ...quote.groups.map((g) => g.sellerId),
        ]),
      ].map(async (id) => {
        available[id] = await listVouchers(id);
      }),
    );
    const mine = await own;
    myVouchers = mine.ok ? mine.vouchers : [];
  }
  const view = state;
  const discount = quote.discountAmount;
  const shipping: ShippingFee | null = quote.shippingQuoted
    ? {
        fee: quote.shippingFee,
        isFree:
          quote.groups.length > 0 &&
          quote.groups.every((g) => g.isFreeShipping),
      }
    : null;
  const total = quote.totalAmount;
  const trackItems = items.map((it, idx) => ({
    itemId: it.listingId,
    itemName: it.title,
    price: it.unitPrice,
    quantity: it.quantity,
    index: idx + 1,
  }));
  const subtotal = quote.itemsSubtotal;

  const nextHref =
    state.step === "address"
      ? view.addr
        ? checkoutHref({ ...view, step: "shipping" })
        : undefined
      : state.step === "shipping"
        ? checkoutHref({ ...view, step: "payment" })
        : checkoutHref({ ...view, step: "confirm" });
  const mobileAction =
    state.step === "confirm" ? (
      <MobilePlaceOrderButton />
    ) : nextHref ? (
      <Link href={nextHref} variant="primary">
        Tiếp tục
      </Link>
    ) : (
      <Button size="lg" disabled>
        Tiếp tục
      </Button>
    );

  const steps = {
    address: <AddressStep addresses={addresses} state={view} />,
    shipping: shipping ? (
      <ShippingStep
        shipping={shipping}
        state={view}
        groups={quote.groups}
        items={items}
      />
    ) : null,
    payment: (
      <PaymentStep
        state={view}
        groups={quote.groups}
        quotes={quote.vouchers}
        enabledMethods={enabledMethods}
        available={available}
        myVouchers={myVouchers}
        shopNames={shopNames}
        xu={quote.xu}
        total={total}
      />
    ),
    confirm:
      (quote.shippingAddress ?? address) && shipping ? (
        <ConfirmStep
          state={view}
          address={
            (quote.shippingAddress ?? address) as NonNullable<typeof address>
          }
          items={items}
          groups={quote.groups}
          shippingQuoted={quote.shippingQuoted}
          shipping={shipping}
          total={total}
          xuAmount={quote.xu.amount}
          trackItems={trackItems}
          vouchers={quote.vouchers}
          payUnavailable={state.payUnavailable}
        />
      ) : null,
  } as const;

  return (
    <section className="space-y-4 md:space-y-6">
      <BeginCheckoutBeacon value={subtotal} items={trackItems} />
      {heading}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3 lg:gap-8">
        <div className="min-w-0 lg:col-span-2">{steps[state.step]}</div>
        <div className="min-w-0">
          <OrderSummary
            itemCount={items.length}
            subtotal={subtotal}
            discount={discount}
            bundleDiscount={cart.bundleDiscountTotal}
            xu={quote.xu.amount}
            total={total}
            voucherCode={state.pv}
            shipping={shipping}
            action={
              <Link
                href={
                  state.items.length > 0
                    ? `/cart?${new URLSearchParams({ items: state.items.join(",") })}`
                    : "/cart"
                }
                variant="ghost"
                size="sm"
                fullWidth
              >
                Quay lại giỏ hàng
              </Link>
            }
            mobileAction={mobileAction}
          />
        </div>
      </div>
    </section>
  );
}
