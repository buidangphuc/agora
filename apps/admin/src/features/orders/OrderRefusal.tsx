import { Alert } from "@fe-platform/ui/adapters/Alert";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export function OrderForbidden() {
  return (
    <Result
      status="403"
      title="Không có quyền"
      subTitle="Tài khoản của bạn không có quyền xem trang này."
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}

export function OrderUnavailable({
  title,
  description,
}: {
  title: string;
  description: string;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title={title} />
      <Alert type="error" description={description} />
    </div>
  );
}
