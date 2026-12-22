import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";
import { GettingStartedPanel } from "./GettingStartedCard";
import { KpiRow } from "./KpiRow";
import { GETTING_STARTED_STEPS } from "./domain/gettingStarted";

/** Same footprint as SellerPageHeader: breadcrumb line, title, description. */
export function HeaderSkeleton() {
  return (
    <div className="space-y-3">
      <div className="w-40">
        <Skeleton variant="text" lines={1} />
      </div>
      <div className="w-64">
        <Skeleton variant="text" lines={1} />
      </div>
      <div className="w-96 max-w-full">
        <Skeleton variant="text" lines={1} />
      </div>
    </div>
  );
}

const KPI_PLACEHOLDERS = ["k1", "k2", "k3", "k4"];

/** The KPI row in its loading state: the very same cells as the page. */
export function KpiRowSkeleton({ count = 4 }: { count?: number }) {
  return (
    <KpiRow
      loading
      cells={KPI_PLACEHOLDERS.slice(0, count).map((key) => ({
        key,
        title: "",
        value: "",
      }))}
    />
  );
}

/** A Card holding a filter bar and table rows. */
export function TableCardSkeleton({
  rows = 5,
  filter = true,
}: { rows?: number; filter?: boolean }) {
  return (
    <Card aria-busy="true">
      <CardHeader>
        <div className="w-40">
          <Skeleton variant="text" lines={1} />
        </div>
      </CardHeader>
      <CardContent>
        <div className="space-y-4">
          {filter && (
            <div className="h-10">
              <Skeleton variant="text" lines={1} />
            </div>
          )}
          <Skeleton variant="text" lines={rows} />
        </div>
      </CardContent>
    </Card>
  );
}

/** A Card holding a form-like block. */
export function FormCardSkeleton({ lines = 5 }: { lines?: number }) {
  return (
    <Card aria-busy="true">
      <CardContent>
        <Skeleton variant="text" lines={lines} />
      </CardContent>
    </Card>
  );
}

const PENDING_STEPS = GETTING_STARTED_STEPS.map((step) => ({
  ...step,
  state: "todo" as const,
}));

/** Placeholder for the getting started card: the hidden card keeps its height. */
export function GettingStartedSkeleton() {
  return (
    <div
      aria-busy="true"
      data-testid="getting-started-skeleton"
      className="relative"
    >
      <div aria-hidden="true" className="invisible">
        <GettingStartedPanel steps={PENDING_STEPS} />
      </div>
      <div className="absolute inset-0">
        <Card>
          <CardContent>
            <Skeleton variant="text" lines={4} />
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
