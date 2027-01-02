import { formatDeliveryDate } from "@/features/order/domain/deliveryDate";
import { listAddresses } from "@/lib/gateway/addresses";
import { calculateShippingFee } from "@/lib/gateway/orders";
import { formatMoney } from "@fe-platform/ui";

function ShippingRow({ children }: { children: React.ReactNode }) {
  return (
    <dl className="text-sm">
      <div className="flex flex-col gap-1 sm:flex-row sm:gap-4">
        <dt className="shrink-0 font-semibold text-text-primary sm:w-24 sm:font-normal sm:text-text-secondary">
          Vận chuyển
        </dt>
        <dd className="min-w-0 leading-relaxed text-text-primary">
          {children}
        </dd>
      </div>
    </dl>
  );
}

const sentFrom = (name?: string) => (name ? `Gửi từ ${name}. ` : null);

const NO_AMOUNT = "Phí vận chuyển tính theo địa chỉ nhận hàng.";

type Quote = NonNullable<Awaited<ReturnType<typeof calculateShippingFee>>>;

function freeFrom(quote: Quote): string {
  return quote.freeShippingFrom
    ? ` Miễn phí cho đơn từ ${formatMoney(quote.freeShippingFrom)}.`
    : "";
}

function rangeText(quote: Quote | null): string {
  if (!quote?.maxFee) return NO_AMOUNT;
  return `Phí vận chuyển từ ${formatMoney(quote.minFee ?? 0)} đến ${formatMoney(quote.maxFee)}.${freeFrom(quote)}`;
}

/** The row without an address: the fee range of `quote`, no amount without one. */
export function ShippingInfoFallback({
  shipFromName,
  quote = null,
}: {
  shipFromName?: string;
  quote?: Quote | null;
}) {
  return (
    <ShippingRow>
      {sentFrom(shipFromName)}
      {rangeText(quote)}
    </ShippingRow>
  );
}

/**
 * PDP shipping row. Signed in with a default address: the fee of its
 * province from order. Otherwise the fee range that order answers with.
 */
export async function ShippingInfo({
  signedIn,
  shipFromProvince,
  shipFromName,
}: {
  signedIn: boolean;
  shipFromProvince: number;
  shipFromName?: string;
}) {
  const addresses = signedIn ? await listAddresses() : [];
  const def = addresses.find((a) => a.isDefault);
  const quote = await calculateShippingFee(
    shipFromProvince,
    def?.province ?? 0,
    0,
  );
  if (!def || !quote) {
    return <ShippingInfoFallback shipFromName={shipFromName} quote={quote} />;
  }
  const date = formatDeliveryDate(quote.estimatedDeliveryAt);
  return (
    <ShippingRow>
      {sentFrom(shipFromName)}
      Phí vận chuyển đến {def.provinceName}: {formatMoney(quote.shippingFee)}.
      {freeFrom(quote)}
      {date ? ` Nhận hàng dự kiến ${date}.` : null}
    </ShippingRow>
  );
}
