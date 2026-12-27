import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export function StaffRefusal({ forbidden }: { forbidden: boolean }) {
  return (
    <Result
      status={forbidden ? "403" : "error"}
      title={forbidden ? "Không có quyền" : "Chưa tải được dữ liệu"}
      subTitle={
        forbidden
          ? "Chỉ chủ sàn được quản lý nhân viên và nhóm quyền."
          : "Vui lòng thử lại sau."
      }
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}
