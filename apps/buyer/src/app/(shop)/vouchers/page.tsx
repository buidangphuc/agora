import { MyVouchersSection } from "@/features/voucher/MyVouchersSection";
import { VouchersView } from "@/features/voucher/VouchersView";
import {
  parseVoucherTab,
  voucherTabHref,
} from "@/features/voucher/domain/tabs";
import { listMyVouchers, listVouchers } from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import { loginPath } from "@fe-platform/session/return-url";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Kho Voucher & Mã Giảm Giá",
  description: "Xem các mã giảm giá và voucher đang có trên Marketplace.",
};

export default async function VouchersPage(props: {
  searchParams: Promise<{ type?: string | string[] }>;
}) {
  const searchParams = await props.searchParams;
  // Real vouchers from the promotion service via the gateway (server-only). Empty on
  // any outage so the page still renders.
  const [vouchers, mine] = await Promise.all([
    listVouchers(),
    listMyVouchers(),
  ]);
  const type = parseVoucherTab(searchParams.type);
  const saved = new Set(
    mine.ok ? mine.vouchers.filter((v) => v.saved).map((v) => v.id) : [],
  );

  return (
    <section className="space-y-8 py-2">
      {mine.ok && <MyVouchersSection vouchers={mine.vouchers} />}
      <VouchersView
        vouchers={vouchers.map((v) => ({ ...v, saved: saved.has(v.id) }))}
        type={type}
        loginHref={getPrincipal() ? undefined : loginPath(voucherTabHref(type))}
      />
    </section>
  );
}
