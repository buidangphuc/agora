import { Alert } from "@fe-platform/ui/adapters/Alert";

import { RetryRead } from "./RetryRead";

export function ReadFailure({ text }: { text: string }) {
  return (
    <div className="flex flex-col items-start gap-2">
      <Alert type="error" description={text} />
      <RetryRead />
    </div>
  );
}
