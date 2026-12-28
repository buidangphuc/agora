import { Alert } from "@fe-platform/ui/adapters/Alert";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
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

export function OrderUnavailable({ description }: { description: string }) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <Alert type="error" description={description} />
    </div>
  );
}
