import { toAddressView, toQuoteView } from "../../../../domain/checkout";
import { paymentOptions } from "../../../../domain/payment-methods";
import { errorMessage, guarded } from "../../../../lib/guard";
import { CheckoutView } from "./CheckoutView";
import { createAddress, placeOrder } from "./actions";

export const dynamic = "force-dynamic";

export default async function CheckoutPage({
  searchParams,
}: {
  searchParams: Promise<{ address?: string; error?: string }>;
}) {
  const sp = await searchParams;
  const message = errorMessage(sp.error);
  const data = await guarded("/shop/checkout", async (c) => {
    const cart = await c.cart.getCart({});
    const addresses = (await c.address.listAddresses({})).addresses.map(
      toAddressView,
    );
    const selected =
      addresses.find((a) => a.id === sp.address) ??
      addresses.find((a) => a.isDefault) ??
      addresses[0];
    const empty = (cart.cart?.items.length ?? 0) === 0;
    if (empty || !selected)
      return { empty, addresses, selected, quote: undefined, methods: [] };
    const quote = toQuoteView(
      await c.order.previewCheckout({ addressId: selected.id }),
    );
    const { methods } = await c.payment.listPaymentMethods({});
    return { empty, addresses, selected, quote, methods };
  });
  return (
    <CheckoutView
      empty={data.empty}
      message={message}
      addresses={data.addresses}
      selected={data.selected}
      quote={data.quote}
      paymentOptions={paymentOptions(data.methods)}
      placeOrder={placeOrder}
      createAddress={createAddress}
    />
  );
}
