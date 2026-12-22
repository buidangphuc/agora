import "server-only";

export { isoTs, mapOrder } from "@fe-platform/contract/views/orders";
export type {
  ViewOrder,
  ViewOrderItem,
} from "@fe-platform/contract/views/orders";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export function gateway() {
  return makeClients(getToken());
}
