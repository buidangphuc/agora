import { Link } from "@fe-platform/ui/adapters/Link";

const TABS = [
  { key: "payouts", href: "/admin/payouts", label: "Rút tiền" },
  { key: "refunds", href: "/admin/payouts/refunds", label: "Hoàn tiền" },
] as const;

export function PayoutTabs({
  current,
  open,
}: {
  current: (typeof TABS)[number]["key"];
  open: Record<(typeof TABS)[number]["key"], boolean>;
}) {
  return (
    <nav aria-label="Tiền ra" className="flex gap-3 text-sm">
      {TABS.filter((tab) => open[tab.key]).map((tab) => (
        <Link
          key={tab.key}
          href={tab.href}
          variant={tab.key === current ? "primary" : "ghost"}
          size="sm"
          aria-current={tab.key === current ? "page" : undefined}
        >
          {tab.label}
        </Link>
      ))}
    </nav>
  );
}
