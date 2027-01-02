import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
import type { Metadata } from "next";

import { ForbiddenView } from "@/components/shell/ForbiddenView";
import { logoutAction } from "@/features/auth/actions";

export const metadata: Metadata = {
  title: NO_PERMISSION_TITLE,
  referrer: "no-referrer",
};

export default function ForbiddenPage() {
  return <ForbiddenView onLogout={logoutAction} />;
}
