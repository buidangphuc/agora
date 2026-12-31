import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import type { ServiceHealthStatus } from "@fe-platform/contract/views/labels/types";

export type { ServiceHealthStatus };

export type TrackingStatus = "OK" | "DEGRADED";

export type TrackingReason =
  | "stale"
  | "lagging"
  | "incomplete"
  | "ga4_missing"
  | "ga4_divergence";

export const CALLER_STATUS_REASONS: UserStatusReason[] = [
  UserStatusReason.POLICY_VIOLATION,
  UserStatusReason.FRAUD,
  UserStatusReason.COUNTERFEIT,
  UserStatusReason.ABUSE,
  UserStatusReason.SCAM,
  UserStatusReason.SPAM,
  UserStatusReason.OTHER,
];

export function statusReasonText(reason: UserStatusReason): string {
  if (reason === UserStatusReason.UNSPECIFIED) return "";
  return labelOf("userStatusReason", UserStatusReason[reason]);
}

export function serviceHealthText(code: string): string {
  return labelOf("serviceHealth", code);
}

export function trackingStatusText(code: string): string {
  return labelOf("trackingHealth", code);
}

export function trackingReasonText(code: string): string {
  return labelOf("trackingIssue", code);
}
