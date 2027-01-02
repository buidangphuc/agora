import type { Metadata } from "next";

import { CreateVoucherForm } from "@/features/vouchers/CreateVoucherForm";
import {
  NO_ADMIN_SCOPE,
  VoucherForbidden,
} from "@/features/vouchers/VoucherForbidden";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Tạo voucher sàn",
  description: "Tạo voucher áp dụng cho toàn sàn.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function NewVoucherPage() {
  const { principal, allowed } = requirePermission("voucher.edit");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/vouchers/new");
    return null;
  }
  if (!allowed) {
    return <VoucherForbidden subTitle={NO_ADMIN_SCOPE} />;
  }
  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 md:gap-8">
      <PageHeader
        app="work"
        back={{ href: "/admin/vouchers", label: "Về danh sách voucher sàn" }}
        title="Tạo voucher sàn"
        description="Voucher áp dụng cho mọi người mua trên toàn sàn. Kiểm tra kỹ trước khi tạo vì chưa thể sửa hay ngừng voucher sau đó."
      />
      <CreateVoucherForm />
    </div>
  );
}
