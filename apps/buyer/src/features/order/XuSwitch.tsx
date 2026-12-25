"use client";

import { formatXu } from "@/components/ui/format";
import type { ViewCheckoutXu } from "@/lib/gateway/orders";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Link } from "@fe-platform/ui/adapters/Link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";

const dong = (amount: number) => `${amount.toLocaleString("vi-VN")}đ`;

function whyNot(xu: ViewCheckoutXu): string {
  if (!xu.available)
    return "Chưa đọc được số xu của bạn. Bạn vẫn đặt hàng được mà không dùng xu.";
  if (xu.balance === 0)
    return "Bạn chưa có xu. Điểm danh mỗi ngày hoặc mời bạn bè để nhận xu.";
  if (xu.firstPurchaseNeeded)
    return `Bạn có ${formatXu(xu.balance)}. Bạn dùng được xu sau khi hoàn thành một đơn hàng có trả bằng tiền.`;
  return "Đơn này không còn số tiền nào để trả bằng xu.";
}

export function XuSwitch({ xu, on }: { xu: ViewCheckoutXu; on: boolean }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [checked, setChecked] = useState(on);

  function toggle(next: boolean) {
    setChecked(next);
    const params = new URLSearchParams(searchParams.toString());
    if (next) params.set("xu", "1");
    else params.delete("xu");
    router.replace(`${pathname}?${params.toString()}`);
  }

  if (xu.usable <= 0) {
    return (
      <div className="space-y-1 text-sm text-text-secondary">
        <p>{whyNot(xu)}</p>
        {xu.available && (
          <Link href="/account/xu" variant="subtle">
            Xem cách nhận và dùng xu
          </Link>
        )}
      </div>
    );
  }
  return (
    <div className="space-y-1">
      <Checkbox checked={checked} onCheckedChange={toggle} label="Dùng xu" />
      <p className="text-sm text-text-secondary">
        {`Bạn có ${formatXu(xu.balance)} (1 xu = 1đ). Dùng ${formatXu(xu.usable)} để giảm ${dong(xu.usable)}`}
      </p>
    </div>
  );
}
