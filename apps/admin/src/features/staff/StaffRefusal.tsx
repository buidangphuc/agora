import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export function StaffRefusal({
  title,
  forbidden,
}: {
  title: string;
  forbidden: boolean;
}) {
  const result = (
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
  if (forbidden) return result;
  return (
    <section className="flex flex-col gap-6">
      <PageHeader app="work" title={title} />
      {result}
    </section>
  );
}
