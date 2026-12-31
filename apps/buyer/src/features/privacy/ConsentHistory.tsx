import type { ConsentEntry } from "@/lib/gateway/privacy";
import { labelOf } from "@fe-platform/contract/views/labels";

export function ConsentHistory({ records }: { records: ConsentEntry[] }) {
  if (records.length === 0) {
    return (
      <p className="text-sm text-text-secondary">Chưa có lịch sử đồng ý.</p>
    );
  }
  return (
    <ul aria-label="Lịch sử đồng ý" className="flex flex-col gap-2 text-sm">
      {records.map((r, i) => (
        <li key={`${r.purpose}-${i}`} className="flex flex-wrap gap-2">
          <span>{labelOf("consentPurpose", r.purpose)}</span>
          <span>{r.granted ? "Đồng ý" : "Từ chối"}</span>
          <span className="text-text-secondary">Phiên bản {r.version}</span>
        </li>
      ))}
    </ul>
  );
}
