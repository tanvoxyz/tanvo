import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { FeatureService, type Privilege, PrivilegeValueType } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section } from "@tanvo/ui/card";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { orDash } from "../../plans/-kit.tsx";
import { valueTypeKey } from "../-form.tsx";

export const Route = createFileRoute("/o/$org/features/$featureId/")({
  component: FeatureOverview,
});

function FeatureOverview() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { featureId } = Route.useParams();
  const { data } = useSuspenseQuery(FeatureService.method.getFeature, { featureId });
  const f = data.feature!;
  const [deleting, setDeleting] = useState<Privilege | null>(null);
  const del = useMutation(FeatureService.method.deleteFeaturePrivilege);
  const canUpdate = org.can("features:update");
  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("features.privileges.title")} description={t("features.privileges.overviewHint")}>
          <Card padded={false}>
            {f.privileges.length === 0 ? (
              <p className="px-4 py-4 text-callout text-fg-muted">{t("features.privileges.none")}</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-callout">
                  <thead>
                    <tr className="border-b border-divider text-left text-caption text-fg-muted">
                      <th className="px-4 py-2 font-medium">{t("common.name")}</th>
                      <th className="px-4 py-2 font-medium">{t("features.privileges.valueType")}</th>
                      <th className="px-4 py-2 font-medium">{t("features.privileges.options")}</th>
                      <th className="w-12" />
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-divider">
                    {f.privileges.map((p) => (
                      <tr key={p.code}>
                        <td className="px-4 py-2.5 align-top">
                          <span className="flex flex-col">
                            <span className="font-medium text-fg">{p.name || p.code}</span>
                            <span className="font-mono text-caption text-fg-muted">{p.code}</span>
                          </span>
                        </td>
                        <td className="px-4 py-2.5 align-top text-fg">
                          {t(`features.valueTypes.${valueTypeKey(p.valueType)}`)}
                        </td>
                        <td className="px-4 py-2.5 align-top">
                          {p.valueType === PrivilegeValueType.SELECT ? (
                            <span className="flex flex-wrap gap-1">
                              {p.selectOptions.map((o) => (
                                <Badge key={o}>{o}</Badge>
                              ))}
                            </span>
                          ) : (
                            orDash(undefined)
                          )}
                        </td>
                        <td className="px-2 py-1.5 text-right align-top">
                          <RowMenu
                            items={[
                              canUpdate && {
                                label: t("common.delete"),
                                icon: "delete",
                                danger: true,
                                onClick: () => setDeleting(p),
                              },
                            ]}
                          />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </Section>
        {f.description && (
          <Section title={t("common.description")}>
            <Card>
              <p className="whitespace-pre-wrap text-callout text-fg">{f.description}</p>
            </Card>
          </Section>
        )}
      </div>
      <Card>
        <DescriptionList
          items={[
            { label: t("common.code"), value: <Code>{f.code}</Code> },
            { label: t("common.id"), value: <span className="font-mono text-caption">{f.id}</span> },
            { label: t("common.createdAt"), value: <DateTime value={dateOf(f.createdAt)} time /> },
            { label: t("common.updatedAt"), value: <DateTime value={dateOf(f.updatedAt)} time /> },
          ]}
        />
      </Card>
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name || deleting?.code || "" })}
        description={t("features.privileges.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await del.mutateAsync({ featureId: f.id, privilegeCode: deleting.code });
          await queryClient.invalidateQueries();
          toast(t("features.privileges.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </div>
  );
}
