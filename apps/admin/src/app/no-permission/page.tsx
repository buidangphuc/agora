import type { Metadata } from "next";

import { NoPermission } from "@/components/shell/NoPermission";

export const metadata: Metadata = {
  title: "Tài khoản chưa được giao quyền",
  referrer: "no-referrer",
};

export default function NoPermissionPage() {
  return <NoPermission />;
}
