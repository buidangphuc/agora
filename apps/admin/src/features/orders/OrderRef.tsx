import { Link } from "@fe-platform/ui/adapters/Link";

import { orderHref } from "./domain/orderFilters";

export function OrderRef({ id, link }: { id: string; link: boolean }) {
  const name = `#${id.slice(0, 8)}`;
  return link ? (
    <Link href={orderHref(id)} title={id}>
      {name}
    </Link>
  ) : (
    <span className="font-mono" title={id}>
      {name}
    </span>
  );
}
