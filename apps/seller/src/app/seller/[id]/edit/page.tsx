import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { notFound } from "next/navigation";

import { ListingForm } from "@/features/listing/ListingForm";
import { ModerationBanner } from "@/features/listing/ModerationBanner";
import { LinkButton } from "@/features/seller/LinkButton";
import {
  isHeldByShop,
  isListingLocked,
} from "@/features/seller/domain/listingStatus";
import { PRODUCTS_HREF } from "@/features/seller/nav";
import { listCategories } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

import { loadListing } from "./data";

export const dynamic = "force-dynamic";

export const metadata = { title: "Chỉnh sửa sản phẩm" };

export default async function SellerEditPage(props: {
  params: Promise<{ id: string }>;
}) {
  const params = await props.params;
  if (!getPrincipal())
    redirectGuestToLogin(`/seller/${encodeURIComponent(params.id)}/edit`);
  if (!hasScope("listing.write")) return null;

  const [listing, categories] = await Promise.all([
    loadListing(params.id),
    listCategories(),
  ]);
  if (!listing) {
    notFound();
    return null;
  }

  if (getPrincipal()?.id !== listing.sellerId) {
    return (
      <Result
        status="error"
        title="Không có quyền chỉnh sửa"
        subTitle="Bạn không phải là người sở hữu sản phẩm này."
        extra={<LinkButton href="/seller">Quay lại Kênh người bán</LinkButton>}
      />
    );
  }

  return (
    <>
      <PageHeader
        app="work"
        title="Chỉnh sửa sản phẩm"
        description={`Cập nhật thông tin, giá bán và tồn kho cho mã ${listing.id.slice(0, 8)}.`}
        back={{ href: PRODUCTS_HREF, label: "Tất cả sản phẩm" }}
      />
      <ModerationBanner
        status={listing.status}
        moderation={listing.moderation}
      />
      <ListingForm
        readOnly={isListingLocked(listing)}
        listingId={listing.id}
        categories={categories}
        submitLabel="Lưu thay đổi"
        defaults={{
          id: listing.id,
          title: listing.title,
          description: listing.description,
          price: listing.price,
          currency: listing.currency,
          status: isHeldByShop(listing) ? "published" : listing.status,
          imageKeys: listing.imageKeys,
          categoryId: listing.categoryId,
          stock: listing.stock,
          variants: listing.variants,
        }}
      />
    </>
  );
}
