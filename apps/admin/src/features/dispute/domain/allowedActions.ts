import type { ViewDispute } from "@/lib/gateway/disputes";

export type DisputeAction = "investigate" | "note" | "resolve" | "reject";

export function allowedDisputeActions(
  d: ViewDispute,
  settled = false,
): DisputeAction[] {
  if (settled && (d.status === "OPEN" || d.status === "INVESTIGATING")) {
    return ["reject"];
  }
  switch (d.status) {
    case "OPEN":
      return ["investigate", "reject"];
    case "INVESTIGATING":
      return ["note", "resolve", "reject"];
    default:
      return [];
  }
}
