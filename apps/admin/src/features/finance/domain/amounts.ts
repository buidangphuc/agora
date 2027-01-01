import { formatPrice } from "@/components/ui/format";

export {
  formatMoney,
  formatParts,
  formatXu,
} from "@fe-platform/contract/views/money";

export const walletMoney = (amount: number) =>
  amount < 0 ? `-${formatPrice(-amount)}` : formatPrice(amount);
