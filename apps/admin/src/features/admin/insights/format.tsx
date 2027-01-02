import type { ReactNode } from "react";

import { NativeSelect } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";

export const NO_DATA = "—";

export function pct(v: number | null | undefined): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  return `${(v * 100).toFixed(1)}%`;
}

export function num(v: number | bigint | null | undefined): string {
  if (v === null || v === undefined) return NO_DATA;
  return v.toLocaleString("en-US");
}

export const UNAVAILABLE_TEXT = "Tạm thời không có số liệu";

export type ReportChoices = Partial<
  Record<"window" | "weeks" | "range" | "flag", string>
>;

export function Note({ children }: { children: ReactNode }) {
  return <p className="text-sm text-text-secondary">{children}</p>;
}

export function Report({
  testId,
  title,
  children,
}: {
  testId: string;
  title: string;
  children: ReactNode;
}) {
  return (
    <section data-testid={testId}>
      <Card padded>
        <div className="space-y-4">
          <h2 className="text-base font-semibold text-text-primary">{title}</h2>
          {children}
        </div>
      </Card>
    </section>
  );
}

export function ReportForm({
  keep = {},
  own,
  children,
}: {
  keep?: ReportChoices;
  own: (keyof ReportChoices)[];
  children: ReactNode;
}) {
  return (
    <form method="get" className="flex flex-wrap items-end gap-3">
      {Object.entries(keep)
        .filter(([name]) => !own.includes(name as keyof ReportChoices))
        .map(([name, value]) => (
          <input key={name} type="hidden" name={name} value={value} />
        ))}
      {children}
      <Button type="submit" variant="secondary">
        Xem
      </Button>
    </form>
  );
}

export function RangeSelect({
  rangeDays,
}: {
  rangeDays: 7 | 14 | 30;
}) {
  return (
    <NativeSelect
      key={rangeDays}
      label="Khoảng"
      name="range"
      defaultValue={String(rangeDays)}
      options={[7, 14, 30].map((d) => ({
        value: String(d),
        label: `${d} ngày`,
      }))}
    />
  );
}
