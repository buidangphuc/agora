import { formatXu } from "@/components/ui/format";

export function XuLossNote({ balance }: { balance: number | null }) {
  if (balance === 0) return null;
  return (
    <p className="text-sm text-text-secondary">
      {balance === null
        ? "Chưa tải được số xu. Số xu còn lại sẽ mất khi tài khoản bị xóa."
        : `Bạn còn ${formatXu(balance)}. Số xu này sẽ mất khi tài khoản bị xóa.`}
    </p>
  );
}
