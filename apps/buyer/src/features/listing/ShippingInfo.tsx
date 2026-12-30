import { formatPrice } from "@/components/ui/format";
import { formatDeliveryDate } from "@/features/order/domain/deliveryDate";
import {
  FREE_SHIPPING_THRESHOLD,
  SHIPPING_FEE_RANGE,
} from "@/features/order/domain/shippingCopy";
import { listAddresses } from "@/lib/gateway/addresses";
import { calculateShippingFee } from "@/lib/gateway/orders";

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

const rangeText = (
  <>
    Phí vận chuyển từ {formatPrice(SHIPPING_FEE_RANGE.min)} đến{" "}
    {formatPrice(SHIPPING_FEE_RANGE.max)}. Miễn phí cho đơn từ{" "}
    {formatPrice(FREE_SHIPPING_THRESHOLD)}.
  </>
);

const sentFrom = (name?: string) => (name ? `Gửi từ ${name}. ` : null);

/** Suspense fallback while the fee of the buyer's province loads: the same range copy. */
export function ShippingInfoFallback({
  shipFromName,
}: {
  shipFromName?: string;
}) {
  return (
    <ShippingRow>
      {sentFrom(shipFromName)}
      {rangeText}
    </ShippingRow>
  );
}

/**
 * PDP shipping row. Signed in with a default address: the fee of its
 * province from order. Anonymous, no default address or a failed quote: the range.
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
  let province: string | null = null;
  let fee: number | null = null;
  let date: string | null = null;
  if (signedIn) {
    const addresses = await listAddresses();
    const def = addresses.find((a) => a.isDefault);
    if (def) {
      const quote = await calculateShippingFee(
        shipFromProvince,
        def.province,
        0,
      );
      if (quote) {
        province = def.provinceName;
        fee = quote.shippingFee;
        date = formatDeliveryDate(quote.estimatedDeliveryAt);
      }
    }
  }
  if (fee === null) {
    return <ShippingInfoFallback shipFromName={shipFromName} />;
  }
  return (
    <ShippingRow>
      {sentFrom(shipFromName)}
      Phí vận chuyển đến {province}: {formatPrice(fee)}. Miễn phí cho đơn từ{" "}
      {formatPrice(FREE_SHIPPING_THRESHOLD)}.
      {date ? ` Nhận hàng dự kiến ${date}.` : null}
    </ShippingRow>
  );
}
