import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";

import type { QuoteResult } from "./actions";

export function QuoteNotice({
  result,
  onRetry,
}: {
  result: QuoteResult | null;
  onRetry: () => void;
}) {
  if (result === null) {
    return (
      <output className="text-sm text-text-secondary">
        Đang tính số tiền hoàn...
      </output>
    );
  }
  if (result.status === "refused") {
    return <Alert type="error" description={result.error} />;
  }
  if (result.status === "ok") return null;
  return (
    <div className="flex flex-col items-start gap-2">
      <Alert type="error" description="Chưa tính được số tiền hoàn." />
      <Button type="button" variant="secondary" onClick={onRetry}>
        Thử lại
      </Button>
    </div>
  );
}
