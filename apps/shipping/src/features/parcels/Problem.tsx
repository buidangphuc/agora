import { ReadFailed } from "./ReadFailed";

export function Problem({ kind }: { kind: string }) {
  return kind === "forbidden" ? (
    <ReadFailed text="Không có quyền" retry={false} />
  ) : (
    <ReadFailed text="Không tải được dữ liệu, vui lòng thử lại" />
  );
}
