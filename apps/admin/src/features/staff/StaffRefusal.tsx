import { ReadFailure } from "@/features/undos/ReadFailure";
import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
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
  if (forbidden) {
    return (
      <Result
        status="403"
        title={NO_PERMISSION_TITLE}
        subTitle="Chỉ chủ sàn được quản lý nhân viên và nhóm quyền."
        extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
      />
    );
  }
  return (
    <section className="flex flex-col gap-6">
      <PageHeader app="work" title={title} />
      <ReadFailure text="Chưa tải được dữ liệu. Vui lòng thử lại sau." />
    </section>
  );
}
