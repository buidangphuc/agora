import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
import { redirect } from "next/navigation";

import { LabelRetry } from "@/features/eval/LabelRetry";
import { LabelTask } from "@/features/eval/LabelTask";
import { nextTask } from "@/lib/gateway/eval";
import { canLabel, mustChangePassword } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Result } from "@fe-platform/ui/adapters/Result";

export const dynamic = "force-dynamic";

function Forbidden() {
  return (
    <main className="mx-auto w-full max-w-page px-4 py-10">
      <Result status="403" title={NO_PERMISSION_TITLE} />
    </main>
  );
}

export default async function LabelPage() {
  const principal = getPrincipal();
  if (!principal) return redirectGuestToLogin("/label");
  if (mustChangePassword(principal)) return redirect("/change-password");
  if (!canLabel(principal)) return <Forbidden />;

  const res = await nextTask();
  switch (res.status) {
    case "ok":
      return <LabelTask task={res.task} remaining={res.remaining} />;
    case "unauthenticated":
      return redirectGuestToLogin("/label");
    case "forbidden":
      return <Forbidden />;
    case "not_found":
      return (
        <main className="mx-auto w-full max-w-page px-4 py-10">
          <Result status="info" title="Nhiệm vụ không còn khả dụng" />
        </main>
      );
    default:
      return (
        <main className="mx-auto w-full max-w-page px-4 py-10">
          <Result
            status="error"
            title="Không tải được nhiệm vụ"
            extra={<LabelRetry />}
          />
        </main>
      );
  }
}
