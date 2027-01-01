import { getPaymentMethodText } from "@fe-platform/contract/views/payment";
import { notFound, redirect } from "next/navigation";

import { PaymentSimulator } from "@/features/payment/PaymentSimulator";
import { attemptOutcome } from "@/features/payment/domain/attemptOutcome";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";

import { loadAttempt } from "../../data";

export const dynamic = "force-dynamic";

export default async function MockProviderPage({
  params,
}: {
  params: Promise<{ attemptId: string }>;
}) {
  const { attemptId } = await params;
  const attempt = await loadAttempt(attemptId);
  if (!attempt) notFound();
  if (attempt.confirming || attemptOutcome(attempt) !== "waiting") {
    redirect(`/checkout/pay/return?attempt=${encodeURIComponent(attempt.id)}`);
  }
  return (
    <section className="mx-auto w-full min-w-0 max-w-xl space-y-4 md:space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Trang thanh toán thử</CardTitle>
        </CardHeader>
        <CardContent>
          <Descriptions
            column={1}
            items={[
              {
                key: "orders",
                label: "Số đơn hàng",
                children: attempt.items.length,
              },
              {
                key: "amount",
                label: "Số tiền",
                children: <PriceTag price={attempt.amount} size="lg" />,
              },
              {
                key: "method",
                label: "Phương thức",
                children: getPaymentMethodText(attempt.method),
              },
            ]}
          />
        </CardContent>
      </Card>
      <PaymentSimulator attemptId={attempt.id} />
    </section>
  );
}
