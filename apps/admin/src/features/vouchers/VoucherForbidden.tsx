import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const GATEWAY_DENIED = "Gateway từ chối quyền cho phiên đăng nhập này.";
export const NO_ADMIN_SCOPE =
  "Tài khoản của bạn không có quyền quản lý voucher sàn.";

export function VoucherForbidden({ subTitle }: { subTitle: string }) {
  return (
    <Result
      status="403"
      title="Không có quyền"
      subTitle={subTitle}
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}
