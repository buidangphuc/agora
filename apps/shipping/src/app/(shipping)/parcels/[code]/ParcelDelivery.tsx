import { Delivery } from "@/features/parcels/Delivery";
import { toDeliveryRow } from "@/features/parcels/domain/delivery";
import type { loadProvinces } from "@/lib/provinces";
import { load } from "@/lib/session";

export async function ParcelDelivery({
  path,
  orderId,
  provinces,
}: {
  path: string;
  orderId: string;
  provinces: Awaited<ReturnType<typeof loadProvinces>>;
}) {
  const answer = await load(path, ({ order }) =>
    order.getDeliveryDetails({ orderId }),
  );
  return (
    <Delivery
      delivery={answer.ok ? toDeliveryRow(answer.value, provinces) : undefined}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
