import { toOrderView } from "../../../domain/orders";
import { guarded } from "../../../lib/guard";
import { DashboardView } from "./DashboardView";

export const dynamic = "force-dynamic";

export default async function Dashboard() {
  const orders = (
    await guarded("/dashboard", (c) => c.order.listBuyerOrders({}))
  ).orders.map(toOrderView);
  return <DashboardView orders={orders} />;
}
