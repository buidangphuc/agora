import {
  OrderStatus,
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { ORDER_STATUS_OPTIONS } from "./orderFilters";

export const orderStatusLabel = (status: OrderStatus) =>
  ORDER_STATUS_OPTIONS.find((o) => o.status === status)?.label ??
  "Không xác định";

export const SAGA_STEP_TITLES: Record<SagaStepKind, string> = {
  [SagaStepKind.UNSPECIFIED]: "Bước không xác định",
  [SagaStepKind.ORDER_CREATED]: "Khởi tạo đơn hàng",
  [SagaStepKind.STOCK_RESERVED]: "Giữ tồn kho",
  [SagaStepKind.PAYMENT]: "Thanh toán",
  [SagaStepKind.CONFIRMATION]: "Xác nhận và giao vận",
  [SagaStepKind.COMPENSATION]: "Hoàn tác và trả tồn kho",
};

export const SAGA_STEP_STATES: Record<SagaStepStatus, string> = {
  [SagaStepStatus.UNSPECIFIED]: "Không xác định",
  [SagaStepStatus.PENDING]: "Đang chờ",
  [SagaStepStatus.SUCCESS]: "Thành công",
  [SagaStepStatus.SKIPPED]: "Bỏ qua",
  [SagaStepStatus.COMPENSATED]: "Đã hoàn tác",
};
