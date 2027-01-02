import { Link } from "@fe-platform/ui/adapters/Link";

export function ProjectNotice() {
  return (
    <div
      role="note"
      className="border-b border-border-warning-subtle bg-surface-warning px-4 text-center text-xs text-text-primary"
    >
      Đồ án học tập, phi thương mại.{" "}
      <span className="[&>a]:inline-flex [&>a]:min-h-touch [&>a]:items-center">
        <Link href="/thong-bao-du-an">Xem chi tiết</Link>
      </span>
    </div>
  );
}
