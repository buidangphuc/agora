import type { Metadata } from "next";

import { ForbiddenView } from "@/components/shell/ForbiddenView";
import { logoutAction } from "@/features/auth/actions";

export const metadata: Metadata = {
  title: "Không có quyền",
  referrer: "no-referrer",
};

export default function ForbiddenPage() {
  return <ForbiddenView onLogout={logoutAction} />;
}
