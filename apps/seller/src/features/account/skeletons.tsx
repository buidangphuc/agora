/**
 * Route loading skeletons for the account screens. Each one reserves the same
 * footprint as the page it stands in for (shell header, menu, card heights),
 * so content replaces it without layout shift.
 */

const block = "animate-pulse bg-surface-skeleton";

function CardBlock({ height }: { height: string }) {
  return <div className={`w-full rounded-xl ${block} ${height}`} />;
}

/** Centred auth card (/login, /register). */
export function AuthCardSkeleton() {
  return (
    <div
      className="mx-auto w-full max-w-sm space-y-4 py-2"
      aria-busy="true"
      aria-live="polite"
      data-testid="page-skeleton"
    >
      <div className={`mx-auto h-8 w-1/2 rounded-lg ${block}`} />
      <CardBlock height="h-96" />
    </div>
  );
}
