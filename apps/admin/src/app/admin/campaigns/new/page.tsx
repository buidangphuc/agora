import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
import type { Metadata } from "next";

import { CreateCampaignForm } from "@/features/campaigns/CreateCampaignForm";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Tạo flash sale",
  description: "Tạo chiến dịch flash sale cho một tin đăng.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function NewCampaignPage() {
  const { principal, allowed } = requirePermission("campaign.edit");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/campaigns/new");
    return null;
  }
  if (!allowed) {
    return (
      <Result
        status="403"
        title={NO_PERMISSION_TITLE}
        subTitle="Tài khoản của bạn không có quyền tạo chiến dịch."
        extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
      />
    );
  }
  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 md:gap-8">
      <PageHeader
        app="work"
        back={{ href: "/admin/campaigns", label: "Danh sách chiến dịch" }}
        title="Tạo flash sale"
        description="Đặt giá flash sale cho một tin đăng trong một khoảng thời gian."
      />
      <CreateCampaignForm />
    </div>
  );
}
