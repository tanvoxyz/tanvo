// The actions on an add-on, shared by its page and the menu of its row in
// the add-on list.
import { useMutation } from "@connectrpc/connect-query";
import { Link } from "@tanstack/react-router";
import { type AddOn, AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import type { ReactNode } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";

/**
 * The actions on an add-on: edit, the entry its row menu leads with (its
 * page shows a button); items, the rest; and dialogs, what they open.
 * onDeleted runs after the add-on was deleted.
 */
export function useAddOnActions(
  a: AddOn,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const del = useMutation(AddOnService.method.deleteAddOn);
  const remove = useDeleteEntry({
    allowed: org.can("addons:delete"),
    title: t("common.deleteTitle", { name: a.name }),
    description: t("addOns.deleteHint"),
    run: () => del.mutateAsync({ addOnId: a.id }),
    deleted: t("addOns.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] = org.can("addons:update")
    ? [
        {
          label: t("common.edit"),
          icon: "edit",
          render: <Link to="/o/$org/add-ons/$addOnId/edit" params={{ org: org.id, addOnId: a.id }} />,
        },
      ]
    : [];
  const items: MenuEntry[] = [
    ...(org.can("addons:create")
      ? [
          {
            label: t("common.duplicate"),
            icon: "duplicate" as const,
            render: <Link to="/o/$org/add-ons/new" params={{ org: org.id }} search={{ from: a.id }} />,
          },
        ]
      : []),
    ...remove.entries,
  ];
  return { edit, items, dialogs: remove.dialog };
}

/** The menu of an add-on's row: edit, duplicate and delete. */
export function AddOnRowMenu({ addOn }: { addOn: AddOn }) {
  const a = useAddOnActions(addOn);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
