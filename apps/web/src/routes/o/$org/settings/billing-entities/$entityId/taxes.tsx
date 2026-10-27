import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { TaxService } from "@tanvo/proto/tanvo/tax/v1/tax_pb";
import { Badge } from "@tanvo/ui/badge";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { AppliedList } from "./-applied.tsx";
import { useEntity, useUpdateEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/taxes")({
  component: EntityTaxes,
});

function EntityTaxes() {
  const t = useT();
  const format = useFormat();
  const org = useOrg();
  const e = useEntity();
  const update = useUpdateEntity();
  const taxes = useQuery(TaxService.method.listTaxes, { pageSize: 1000 });
  return (
    <div className="flex w-full max-w-4xl flex-col gap-8 px-6 py-6">
      <AppliedList
        title={t("settings.entityTaxes")}
        description={t("settings.entityTaxesHint")}
        icon="taxes"
        loading={taxes.isPending}
        available={(taxes.data?.taxes ?? []).map((x) => ({
          id: x.id,
          label: x.name,
          subtitle: <span className="font-mono">{x.code}</span>,
          trailing: <Badge>{format.percent(Number(x.rate) / 100)}</Badge>,
        }))}
        applied={e.taxIds}
        canUpdate={org.can("billing_entities:update") && !e.archivedAt}
        pending={update.pending}
        onChange={(ids) => update.run(e.id, { taxIds: ids }, ["tax_ids"])}
        emptyTitle={t("settings.noEntityTaxes")}
        emptyHint={t("settings.noEntityTaxesHint")}
        addLabel={t("settings.addTax")}
        pickLabel={t("settings.tax")}
        emptyAction={
          <ButtonLink to="/o/$org/settings/taxes" params={{ org: org.id }} size="sm" icon="add">
            {t("settings.newTax")}
          </ButtonLink>
        }
      />
    </div>
  );
}
