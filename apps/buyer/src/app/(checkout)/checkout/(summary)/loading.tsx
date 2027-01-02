import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";

/** Same footprint as a checkout step: step panel + summary card (the shell header streams separately). */
export default function CheckoutLoading() {
  return (
    <section
      className="space-y-4 pb-28 md:space-y-6 lg:pb-0"
      aria-busy="true"
      data-testid="checkout-skeleton"
    >
      <PageHeader app="buyer" title="Thanh toán đơn hàng" />
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3 lg:gap-8">
        <div className="space-y-4 lg:col-span-2">
          <Card>
            <CardHeader>
              <div className="w-40">
                <Skeleton variant="text" lines={1} />
              </div>
            </CardHeader>
            <CardContent>
              <Skeleton variant="text" lines={5} />
            </CardContent>
          </Card>
        </div>
        <div className="hidden lg:block">
          <Card>
            <CardHeader>
              <div className="w-32">
                <Skeleton variant="text" lines={1} />
              </div>
            </CardHeader>
            <CardContent>
              <Skeleton variant="text" lines={4} />
            </CardContent>
          </Card>
        </div>
      </div>
    </section>
  );
}
