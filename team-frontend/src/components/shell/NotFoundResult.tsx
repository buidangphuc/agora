import { Link } from "@fe-platform/ui/adapters/Link";
import { Result } from "@fe-platform/ui/adapters/Result";

export function NotFoundResult() {
  return (
    <Result
      status="404"
      title="Không tìm thấy trang"
      subTitle="Trang bạn đang tìm không tồn tại hoặc đã được di chuyển."
      extra={
        <Link href="/" variant="primary" size="sm">
          Về trang chủ
        </Link>
      }
    />
  );
}
