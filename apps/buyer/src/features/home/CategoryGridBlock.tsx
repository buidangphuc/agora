import { CategoryBar } from "@/features/listing/CategoryBar";
import { listCategories } from "@/lib/gateway/listings";
import { Card, CardHeader, CardTitle } from "@fe-platform/ui/adapters/Card";

/** Category tiles; renders nothing when the categories call fails or is empty. */
export async function CategoryGridBlock() {
  const categories = await listCategories().catch(() => []);
  if (categories.length === 0) return null;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Danh mục ngành hàng</CardTitle>
      </CardHeader>
      <CategoryBar categories={categories} variant="grid" />
    </Card>
  );
}
