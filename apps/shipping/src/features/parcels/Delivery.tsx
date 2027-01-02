import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";

import { Problem } from "./Problem";
import { ReadFailed } from "./ReadFailed";
import type { DeliveryRow } from "./domain/delivery";

function Receiver({ delivery }: { delivery: DeliveryRow }) {
  if (delivery.erased) return <p>Người mua đã xóa tài khoản</p>;
  return (
    <Descriptions
      items={[
        ["Họ tên", delivery.name],
        ["Số điện thoại", delivery.phone],
        ["Địa chỉ", delivery.address],
      ].map(([label, value]) => ({ key: label, label, children: value }))}
    />
  );
}

export function DeliveryLoading() {
  return <p className="text-text-secondary">Đang tải địa chỉ</p>;
}

export function Delivery({
  delivery,
  problem,
}: {
  delivery?: DeliveryRow;
  problem?: string;
}) {
  if (!delivery) {
    return problem === "forbidden" ? (
      <Problem kind={problem} />
    ) : (
      <ReadFailed text="Chưa tải được địa chỉ" />
    );
  }
  return (
    <>
      <section className="space-y-2">
        <h2 className="text-lg font-semibold text-text-primary">Người nhận</h2>
        <Receiver delivery={delivery} />
      </section>
      <section className="space-y-2">
        <h2 className="text-lg font-semibold text-text-primary">
          Hàng trong kiện
        </h2>
        <ul className="list-disc pl-5">
          {delivery.items.map((item, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: two lines of an order can read the same
            <li key={index}>{item}</li>
          ))}
        </ul>
      </section>
    </>
  );
}
