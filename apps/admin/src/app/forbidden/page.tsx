import { NO_PERMISSION_TITLE } from "@fe-platform/contract/views/access";
import type { Metadata } from "next";

import { Forbidden } from "@/components/shell/Forbidden";

export const metadata: Metadata = {
  title: NO_PERMISSION_TITLE,
  referrer: "no-referrer",
};

export default function ForbiddenPage() {
  return <Forbidden />;
}
