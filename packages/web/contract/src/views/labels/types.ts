import type {
  DisputeRuling,
  DisputeStatus,
} from "../../generated/platform/engagement/v1/engagement_pb";
import type {
  ModerationReason,
  ScreenFlagSource,
} from "../../generated/platform/listing/v1/listing_pb";
import type {
  DiscountType,
  VoucherScope,
} from "../../generated/platform/promotion/v1/promotion_pb";
import type { VoucherRefusal } from "../../generated/platform/promotion/v1/voucher_refusal_pb";
import type {
  KycDocumentType,
  KycRejectReason,
} from "../../generated/platform/verification/v1/verification_pb";
import type { VoucherState } from "../vouchers";

export interface Labels {
  kycDocumentType: Record<keyof typeof KycDocumentType, string>;
  kycRejectReason: Record<keyof typeof KycRejectReason, string>;
  moderationReason: Record<keyof typeof ModerationReason, string>;
  screenFlagSource: Record<keyof typeof ScreenFlagSource, string>;
  disputeStatus: Record<keyof typeof DisputeStatus, string>;
  disputeRuling: Record<keyof typeof DisputeRuling, string>;
  voucherRefusal: Record<keyof typeof VoucherRefusal, string>;
  discountType: Record<keyof typeof DiscountType, string>;
  voucherScope: Record<keyof typeof VoucherScope, string>;
  voucherState: Record<Uppercase<VoucherState>, string>;
  unknown: string;
}

export type LabelSet = Exclude<keyof Labels, "unknown">;
