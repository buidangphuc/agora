import {
  HeaderSkeleton,
  TableCardSkeleton,
} from "@/features/seller/SellerSkeletons";

export default function ProductsLoading() {
  return (
    <div
      className="space-y-8"
      aria-busy="true"
      data-testid="seller-products-skeleton"
    >
      <HeaderSkeleton />
      <TableCardSkeleton rows={8} />
    </div>
  );
}
