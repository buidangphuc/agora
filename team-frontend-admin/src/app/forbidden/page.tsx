import type { Metadata } from "next";

import { Forbidden } from "@/components/shell/Forbidden";

export const metadata: Metadata = {
  title: "Không có quyền",
  referrer: "no-referrer",
};

export default function ForbiddenPage() {
  return <Forbidden />;
}
