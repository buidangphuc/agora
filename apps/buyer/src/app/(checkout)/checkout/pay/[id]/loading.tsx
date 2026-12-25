import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";

/** Same footprint as the payment page: summary card + payment actions. */
export default function PaymentLoading() {
  return (
    <section
      className="mx-auto w-full min-w-0 max-w-xl space-y-4 md:space-y-6"
      aria-busy="true"
      data-testid="payment-skeleton"
    >
      <Card>
        <CardHeader>
          <div className="w-40">
            <Skeleton variant="text" lines={1} />
          </div>
        </CardHeader>
        <CardContent>
          <Skeleton variant="text" lines={3} />
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <div className="w-40">
            <Skeleton variant="text" lines={1} />
          </div>
        </CardHeader>
        <CardContent>
          <div className="space-y-3">
            <Skeleton variant="text" lines={1} />
            <Skeleton variant="text" lines={1} />
          </div>
        </CardContent>
      </Card>
    </section>
  );
}
