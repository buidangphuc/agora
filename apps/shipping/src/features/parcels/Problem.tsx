import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
import { ReadFailed } from "./ReadFailed";

export function Problem({ kind }: { kind: string }) {
  return kind === "forbidden" ? (
    <ReadFailed text={NO_PERMISSION_TITLE} retry={false} />
  ) : (
    <ReadFailed text="Không tải được dữ liệu, vui lòng thử lại" />
  );
}
