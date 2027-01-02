import { components } from "@fe-platform/tokens";
import Link from "next/link";

const { filterBar } = components;

export interface FilterBarProps {
  label: string;
  filters: { id: string; label: string; count?: number; testId?: string }[];
  current: string;
  hrefFor?: (id: string) => string;
  onSelect?: (id: string) => void;
  clearHref?: string;
  onClear?: () => void;
}

export function FilterBar({
  label,
  filters,
  current,
  hrefFor,
  onSelect,
  clearHref,
  onClear,
}: FilterBarProps) {
  return (
    <nav aria-label={label} className={filterBar.root}>
      {filters.map(({ id, label: text, count, testId }) => {
        const chosen = id === current;
        const className = `${filterBar.item} ${chosen ? filterBar.chosen : filterBar.other}`;
        const words = count === undefined ? text : `${text} (${count})`;
        return hrefFor ? (
          <Link
            key={id}
            href={hrefFor(id)}
            data-testid={testId}
            aria-current={chosen ? "true" : undefined}
            className={className}
          >
            {words}
          </Link>
        ) : (
          <button
            key={id}
            type="button"
            data-testid={testId}
            aria-pressed={chosen}
            onClick={() => onSelect?.(id)}
            className={className}
          >
            {words}
          </button>
        );
      })}
      {clearHref ? (
        <Link href={clearHref} className={filterBar.clear}>
          Xóa lọc
        </Link>
      ) : onClear ? (
        <button type="button" onClick={onClear} className={filterBar.clear}>
          Xóa lọc
        </button>
      ) : null}
    </nav>
  );
}
