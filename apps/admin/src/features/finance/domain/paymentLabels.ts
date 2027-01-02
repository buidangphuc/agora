import {
  PaymentRefundSource,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import { refundStatusText } from "@/features/admin/domain/refundParams";

export const refundSourceText = (source: PaymentRefundSource) =>
  labelOf("paymentRefundSource", PaymentRefundSource[source]);

export const hasRefundProvider = (status: ProviderRefundStatus) =>
  status !== ProviderRefundStatus.UNSPECIFIED;

export const refundProviderText = (status: ProviderRefundStatus) =>
  status === ProviderRefundStatus.UNSPECIFIED
    ? "—"
    : refundStatusText(status, false);
