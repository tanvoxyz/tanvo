// The actions on a product, shared by its page and the menu of its row in
// the product list.
import { useMutation } from "@connectrpc/connect-query";
import { type Product, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { type ReactNode, useState } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";
import { ProductSheet } from "./-product-form.tsx";

/**
 * The actions on a product: edit, opening its sheet; items, the rest; and
 * dialogs, what they open. onDeleted runs after the product was deleted.
 */
export function useProductActions(
  p: Product,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; startEdit: () => void; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const [editing, setEditing] = useState(false);
  const del = useMutation(ProductService.method.deleteProduct);
  const remove = useDeleteEntry({
    allowed: org.can("products:delete"),
    title: t("common.deleteTitle", { name: p.name }),
    description: t("products.deleteHint"),
    run: () => del.mutateAsync({ productId: p.id }),
    deleted: t("products.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] = org.can("products:update")
    ? [{ label: t("common.edit"), icon: "edit", onClick: () => setEditing(true) }]
    : [];
  const dialogs = (
    <>
      {editing && <ProductSheet product={p} onClose={() => setEditing(false)} />}
      {remove.dialog}
    </>
  );
  return { edit, startEdit: () => setEditing(true), items: remove.entries, dialogs };
}

/** The menu of a product's row: edit and delete. */
export function ProductRowMenu({ product }: { product: Product }) {
  const a = useProductActions(product);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
