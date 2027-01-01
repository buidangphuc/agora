import { formatPrice } from "@/components/ui/format";

export const walletMoney = (amount: number) =>
  amount < 0 ? `-${formatPrice(-amount)}` : formatPrice(amount);
