import { formatMoney } from "@fe-platform/contract/views/money";
import { components } from "@fe-platform/tokens";
import { cx } from "./cx";

const { priceTag } = components;

export type PriceTagProps = {
  price: number;
  originalPrice?: number;
  size?: "sm" | "md" | "lg" | "xl";
};

/** Price in dong with an optional struck-through original price and discount badge. */
export function PriceTag({ price, originalPrice, size = "md" }: PriceTagProps) {
  const amount = formatMoney(price);
  if (amount === "") return null;
  const sized = priceTag.size[size];
  const discounted = originalPrice !== undefined && originalPrice > price;
  const percent = discounted
    ? Math.round(((originalPrice - price) / originalPrice) * 100)
    : 0;
  return (
    <div className={priceTag.root}>
      <div className={priceTag.price}>
        <span className={sized.price}>{amount}</span>
      </div>
      {discounted && (
        <span className={cx(priceTag.original, sized.original)}>
          {formatMoney(originalPrice)}
        </span>
      )}
      {percent > 0 && (
        <span className={cx(priceTag.discount, sized.discount)}>
          -{percent}%
        </span>
      )}
    </div>
  );
}
