import {
  GATEWAY_DENIED,
  NO_PERMISSION_TITLE,
} from "@fe-platform/contract/views/access";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export { GATEWAY_DENIED };
export const NO_ADMIN_SCOPE =
  "Tài khoản của bạn không có quyền quản lý voucher sàn.";

export function VoucherForbidden({ subTitle }: { subTitle: string }) {
  return (
    <Result
      status="403"
      title={NO_PERMISSION_TITLE}
      subTitle={subTitle}
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}
