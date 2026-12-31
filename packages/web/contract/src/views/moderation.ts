import {
  ModerationReason,
  type ScreenFlag,
  ScreenFlagSource,
} from "../generated/platform/listing/v1/listing_pb";
import { type Language, labelOf } from "./labels";

export const DECISION_REASONS: readonly ModerationReason[] = [
  ModerationReason.PROHIBITED_ITEM,
  ModerationReason.COUNTERFEIT,
  ModerationReason.SCAM,
  ModerationReason.MISLEADING,
  ModerationReason.INAPPROPRIATE,
  ModerationReason.DUPLICATE,
  ModerationReason.OTHER,
];

export const REPORT_REASONS: readonly ModerationReason[] =
  DECISION_REASONS.filter((reason) => reason !== ModerationReason.DUPLICATE);

export function moderationReasonText(
  reason: ModerationReason,
  language?: Language,
): string {
  return labelOf("moderationReason", ModerationReason[reason], language);
}

export type ViewScreenFlag = Pick<ScreenFlag, "source" | "keyword" | "reason">;

export function screenFlagText(
  flag: ViewScreenFlag,
  language?: Language,
): string {
  const value =
    flag.source === ScreenFlagSource.AI
      ? moderationReasonText(flag.reason, language)
      : flag.keyword;
  return labelOf(
    "screenFlagSource",
    ScreenFlagSource[flag.source],
    language,
  ).replace("{value}", () => value);
}
