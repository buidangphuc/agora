import { ReadFailure } from "@/features/undos/ReadFailure";
import {
  NO_PAGE_PERMISSION,
  NO_PERMISSION_TITLE,
} from "@fe-platform/contract/views/access";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export function OrderForbidden() {
  return (
    <Result
      status="403"
      title={NO_PERMISSION_TITLE}
      subTitle={NO_PAGE_PERMISSION}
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
      <ReadFailure text={description} />
    </div>
  );
}
