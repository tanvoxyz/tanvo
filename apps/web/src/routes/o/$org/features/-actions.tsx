// The actions on a feature, shared by its page and the menu of its row in
// the feature list.
import { useMutation } from "@connectrpc/connect-query";
import { Link } from "@tanstack/react-router";
import { type Feature, FeatureService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import type { ReactNode } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";

/**
 * The actions on a feature: edit, the entry its row menu leads with (its
 * page shows a button); items, the rest; and dialogs, what they open.
 * onDeleted runs after the feature was deleted.
 */
export function useFeatureActions(
  f: Feature,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const del = useMutation(FeatureService.method.deleteFeature);
  const remove = useDeleteEntry({
    allowed: org.can("features:delete"),
    title: t("common.deleteTitle", { name: f.name || f.code }),
    description: t("features.deleteHint"),
    run: () => del.mutateAsync({ featureId: f.id }),
    deleted: t("features.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] = org.can("features:update")
    ? [
        {
          label: t("common.edit"),
          icon: "edit",
          render: <Link to="/o/$org/features/$featureId/edit" params={{ org: org.id, featureId: f.id }} />,
        },
      ]
    : [];
  return { edit, items: remove.entries, dialogs: remove.dialog };
}

/** The menu of a feature's row: edit and delete. */
export function FeatureRowMenu({ feature }: { feature: Feature }) {
  const a = useFeatureActions(feature);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
