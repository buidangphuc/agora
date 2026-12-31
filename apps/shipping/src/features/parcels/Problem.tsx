import { Alert } from "@fe-platform/ui/adapters/Alert";

export function Problem({ kind }: { kind: string }) {
  return (
    <Alert
      type="error"
      description={
        kind === "forbidden"
          ? "Không có quyền"
          : "Không tải được dữ liệu, vui lòng thử lại"
      }
    />
  );
}
