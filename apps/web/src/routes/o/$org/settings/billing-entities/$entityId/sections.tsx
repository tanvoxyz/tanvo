import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { InvoiceCustomSectionService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { AppliedList } from "./-applied.tsx";
import { useEntity, useUpdateEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/sections")({
  component: EntitySections,
});

function EntitySections() {
  const t = useT();
  const org = useOrg();
  const e = useEntity();
  const update = useUpdateEntity();
  const sections = useQuery(InvoiceCustomSectionService.method.listInvoiceCustomSections, { pageSize: 1000 });
  return (
    <div className="flex w-full max-w-4xl flex-col gap-8 px-6 py-6">
      <AppliedList
        title={t("settings.entitySections")}
        description={t("settings.entitySectionsHint")}
        icon="invoices"
        loading={sections.isPending}
        available={(sections.data?.invoiceCustomSections ?? []).map((s) => ({
          id: s.id,
          label: s.name,
          subtitle: s.displayName || <span className="font-mono">{s.code}</span>,
        }))}
        applied={e.invoiceCustomSectionIds}
        canUpdate={org.can("billing_entities:update") && !e.archivedAt}
        pending={update.pending}
        onChange={(ids) => update.run(e.id, { invoiceCustomSectionIds: ids }, ["invoice_custom_section_ids"])}
        emptyTitle={t("settings.noEntitySections")}
        emptyHint={t("settings.noEntitySectionsHint")}
        addLabel={t("settings.addSection")}
        pickLabel={t("settings.customSection")}
        emptyAction={
          <ButtonLink to="/o/$org/settings/invoices" params={{ org: org.id }} size="sm" icon="add">
            {t("settings.newSection")}
          </ButtonLink>
        }
      />
    </div>
  );
}
