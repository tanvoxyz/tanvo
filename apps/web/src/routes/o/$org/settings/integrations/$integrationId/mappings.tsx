import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { AddOnService, type ListAddOnsResponse } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { BillableMetricService, type ListBillableMetricsResponse } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type ListProductsResponse, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import {
  type CollectionMapping,
  CollectionMappingType,
  type IntegrationMapping,
  IntegrationService,
  MappableType,
} from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Badge } from "@tanvo/ui/badge";
import { Section } from "@tanvo/ui/card";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { Toolbar } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { Row, RowList } from "../../-layout.tsx";
import { str } from "../../-lib.ts";
import { infoOf, mappingTypeLabels, type ProviderInfo } from "../-providers.ts";
import { useIntegration } from "./-integration.ts";
import {
  currenciesOf,
  type ExternalValues,
  externalChanges,
  externalValues,
  MappingDialog,
} from "./-mapping-dialog.tsx";

type Search = { entity?: string };

export const Route = createFileRoute("/o/$org/settings/integrations/$integrationId/mappings")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    entity: typeof s.entity === "string" && s.entity ? s.entity : undefined,
  }),
  component: Mappings,
});

/** An object of the catalog mapped: an add-on, a billable metric or a product. */
type Mappable = { type: MappableType; id: string; name: string; code: string };

type Editing =
  | { kind: "collection"; type: CollectionMappingType; mapping?: CollectionMapping }
  | { kind: "object"; object: Mappable; mapping?: IntegrationMapping };

type Removing = { kind: "collection"; mapping: CollectionMapping } | { kind: "object"; mapping: IntegrationMapping };

const addOnRows = (r: ListAddOnsResponse) =>
  r.addOns.map((a): Mappable => ({ type: MappableType.ADD_ON, id: a.id, name: a.name, code: a.code }));
const metricRows = (r: ListBillableMetricsResponse) =>
  r.billableMetrics.map(
    (m): Mappable => ({ type: MappableType.BILLABLE_METRIC, id: m.id, name: m.name, code: m.code }),
  );
const productRows = (r: ListProductsResponse) =>
  r.products.map((x): Mappable => ({ type: MappableType.PRODUCT, id: x.id, name: x.name, code: x.code }));

function Mappings() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const navigate = Route.useNavigate();
  const i = useIntegration();
  const p = infoOf(i);
  const { entity } = Route.useSearch();
  const canUpdate = org.can("organization:integrations:update");
  const entities = useQuery(BillingEntityService.method.listBillingEntities, { pageSize: 100 });
  const collections = useQuery(IntegrationService.method.listCollectionMappings, { integrationId: i.id });
  const objects = useQuery(IntegrationService.method.listIntegrationMappings, { integrationId: i.id, pageSize: 1000 });
  const scope = entity ?? "";
  const collectionOf = (type: CollectionMappingType) =>
    collections.data?.collectionMappings.find((m) => m.mappingType === type && m.billingEntityId === scope);
  const objectMappings = useMemo(
    () => (objects.data?.mappings ?? []).filter((m) => m.billingEntityId === scope),
    [objects.data, scope],
  );
  const [editing, setEditing] = useState<Editing | null>(null);
  const [removing, setRemoving] = useState<Removing | null>(null);
  const createCollection = useMutation(IntegrationService.method.createCollectionMapping, { meta: { silent: true } });
  const updateCollection = useMutation(IntegrationService.method.updateCollectionMapping, { meta: { silent: true } });
  const deleteCollection = useMutation(IntegrationService.method.deleteCollectionMapping);
  const createObject = useMutation(IntegrationService.method.createIntegrationMapping, { meta: { silent: true } });
  const updateObject = useMutation(IntegrationService.method.updateIntegrationMapping, { meta: { silent: true } });
  const deleteObject = useMutation(IntegrationService.method.deleteIntegrationMapping);
  if (!p?.mappings) return null;
  // NetSuite currencies are mapped once for the organization.
  const types = p.mappingTypes.filter((x) => !(entity && x === CollectionMappingType.CURRENCIES));

  const save = async (e: Editing, initial: ExternalValues, v: ExternalValues) => {
    const values = {
      externalId: str(v.externalId),
      externalName: str(v.externalName),
      externalAccountCode: str(v.externalAccountCode),
    };
    if (e.kind === "collection") {
      const more = {
        ...values,
        taxNexus: str(v.taxNexus),
        taxType: str(v.taxType),
        taxCode: str(v.taxCode),
        currencies: e.type === CollectionMappingType.CURRENCIES ? currenciesOf(v) : undefined,
      };
      if (e.mapping) {
        const paths = externalChanges(initial, v);
        if (paths.length)
          await updateCollection.mutateAsync({
            integrationId: i.id,
            collectionMapping: { ...more, id: e.mapping.id },
            updateMask: { paths },
          });
      } else {
        await createCollection.mutateAsync({
          integrationId: i.id,
          collectionMapping: { ...more, mappingType: e.type, billingEntityId: entity },
        });
      }
    } else if (e.mapping) {
      const paths = externalChanges(initial, v);
      if (paths.length)
        await updateObject.mutateAsync({
          integrationId: i.id,
          mapping: { ...values, id: e.mapping.id },
          updateMask: { paths },
        });
    } else {
      await createObject.mutateAsync({
        integrationId: i.id,
        mapping: { ...values, mappableType: e.object.type, mappableId: e.object.id, billingEntityId: entity },
      });
    }
    await queryClient.invalidateQueries();
    toast(t("common.saved"), { type: "success" });
  };

  const entityOptions = [
    { value: "", label: t("integrations.allEntities") },
    ...(entities.data?.billingEntities ?? []).map((b) => ({ value: b.id, label: b.name || b.code })),
  ];

  return (
    <div className="flex flex-col gap-8 pb-10">
      <Toolbar
        actions={
          entityOptions.length > 2 && (
            <div className="w-64">
              <Select
                size="sm"
                aria-label={t("settings.billingEntities")}
                value={scope}
                options={entityOptions}
                onValueChange={(v) => void navigate({ search: (s) => ({ ...s, entity: v || undefined }) })}
              />
            </div>
          )
        }
      >
        <p className="text-callout text-fg-muted">
          {entity ? t("integrations.mappingsEntityHint") : t("integrations.mappingsHint", { provider: p.label })}
        </p>
      </Toolbar>

      {collections.isError ? (
        <QueryError className="mx-6" error={collections.error} retry={() => collections.refetch()} />
      ) : (
        <Section className="px-6" title={t("integrations.collections")} description={t("integrations.collectionsHint")}>
          <RowList>
            {types.map((type) => {
              const m = collectionOf(type);
              const label = mappingTypeLabels[type];
              return (
                <Row
                  key={type}
                  title={label ? t(label.label) : String(type)}
                  subtitle={label && t(label.hint)}
                  onClick={canUpdate ? () => setEditing({ kind: "collection", type, mapping: m }) : undefined}
                  trailing={
                    <>
                      <MappedTo
                        provider={p}
                        id={m?.externalId || m?.taxCode || (m && Object.keys(m.currencies).join(", "))}
                        name={m?.externalName}
                      />
                      {canUpdate && (
                        <RowMenu
                          items={[
                            {
                              label: m ? t("common.edit") : t("integrations.map"),
                              icon: m ? "edit" : "link",
                              onClick: () => setEditing({ kind: "collection", type, mapping: m }),
                            },
                            m && {
                              label: t("integrations.unmap"),
                              icon: "delete",
                              danger: true,
                              onClick: () => setRemoving({ kind: "collection", mapping: m }),
                            },
                          ]}
                        />
                      )}
                    </>
                  }
                />
              );
            })}
          </RowList>
        </Section>
      )}

      <ObjectMappings
        title={t("integrations.addOns")}
        description={t("integrations.addOnsHint")}
        mappings={objectMappings}
        method="addOns"
        provider={p}
        canUpdate={canUpdate}
        onEdit={(object, mapping) => setEditing({ kind: "object", object, mapping })}
        onRemove={(mapping) => setRemoving({ kind: "object", mapping })}
      />
      <ObjectMappings
        title={t("integrations.billableMetrics")}
        description={t("integrations.billableMetricsHint")}
        mappings={objectMappings}
        method="metrics"
        provider={p}
        canUpdate={canUpdate}
        onEdit={(object, mapping) => setEditing({ kind: "object", object, mapping })}
        onRemove={(mapping) => setRemoving({ kind: "object", mapping })}
      />
      <ObjectMappings
        title={t("integrations.products")}
        description={t("integrations.productsHint")}
        mappings={objectMappings}
        method="products"
        provider={p}
        canUpdate={canUpdate}
        onEdit={(object, mapping) => setEditing({ kind: "object", object, mapping })}
        onRemove={(mapping) => setRemoving({ kind: "object", mapping })}
      />

      {editing && (
        <EditDialog
          key={editing.kind === "collection" ? `c${editing.type}` : `o${editing.object.id}`}
          editing={editing}
          integrationId={i.id}
          provider={p}
          onClose={() => setEditing(null)}
          onSave={save}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        danger
        title={t("integrations.unmapTitle")}
        description={t("integrations.unmapHint")}
        confirmLabel={t("integrations.unmap")}
        onConfirm={async () => {
          if (!removing) return;
          if (removing.kind === "collection")
            await deleteCollection.mutateAsync({ integrationId: i.id, collectionMappingId: removing.mapping.id });
          else await deleteObject.mutateAsync({ integrationId: i.id, mappingId: removing.mapping.id });
          await queryClient.invalidateQueries();
          toast(t("integrations.unmapped"), { type: "success" });
          setRemoving(null);
        }}
      />
    </div>
  );
}

/** The provider item a row is mapped to, or that it is not. */
function MappedTo({ provider, id, name }: { provider: ProviderInfo; id?: string; name?: string }) {
  const t = useT();
  if (!id) return <Badge tone="warning">{t("integrations.notMapped")}</Badge>;
  return (
    <span className="flex min-w-0 max-w-64 flex-col items-end text-right">
      <span className="truncate text-callout text-fg">{name || id}</span>
      {name && (
        <span className="truncate font-mono text-caption text-fg-subtle" title={provider.label}>
          {id}
        </span>
      )}
    </span>
  );
}

/** The dialog of the mapping being edited. */
function EditDialog({
  editing: e,
  integrationId,
  provider,
  onClose,
  onSave,
}: {
  editing: Editing;
  integrationId: string;
  provider: ProviderInfo;
  onClose: () => void;
  onSave: (e: Editing, initial: ExternalValues, v: ExternalValues) => Promise<void>;
}) {
  const t = useT();
  const [initial] = useState(() => externalValues(e.mapping));
  const label = e.kind === "collection" ? mappingTypeLabels[e.type] : undefined;
  return (
    <MappingDialog
      integrationId={integrationId}
      provider={provider}
      collection={e.kind === "collection" ? e.type : undefined}
      title={t("integrations.mapTitle", {
        name: e.kind === "collection" ? (label ? t(label.label) : "") : e.object.name || e.object.code,
        provider: provider.label,
      })}
      description={label ? t(label.hint) : undefined}
      initial={initial}
      editing={!!e.mapping}
      onClose={onClose}
      onSave={(v) => onSave(e, initial, v)}
    />
  );
}

/** The add-ons, billable metrics or products and the items they are mapped to. */
function ObjectMappings({
  title,
  description,
  mappings,
  method,
  provider,
  canUpdate,
  onEdit,
  onRemove,
}: {
  title: string;
  description: string;
  mappings: IntegrationMapping[];
  method: "addOns" | "metrics" | "products";
  provider: ProviderInfo;
  canUpdate: boolean;
  onEdit: (o: Mappable, m?: IntegrationMapping) => void;
  onRemove: (m: IntegrationMapping) => void;
}) {
  const t = useT();
  const addOns = useList(AddOnService.method.listAddOns, {}, addOnRows, { enabled: method === "addOns" });
  const metrics = useList(BillableMetricService.method.listBillableMetrics, {}, metricRows, {
    enabled: method === "metrics",
  });
  const products = useList(ProductService.method.listProducts, {}, productRows, { enabled: method === "products" });
  const list = method === "addOns" ? addOns : method === "metrics" ? metrics : products;
  const mappingOf = (o: Mappable) => mappings.find((m) => m.mappableType === o.type && m.mappableId === o.id);
  const col = columnsOf<Mappable>();
  const columns = [
    col.display({
      id: "name",
      header: t("common.name"),
      cell: ({ row: { original: o } }) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium text-fg">{o.name}</span>
          <span className="truncate font-mono text-caption text-fg-subtle">{o.code}</span>
        </span>
      ),
    }),
    col.display({
      id: "mapped",
      header: t("integrations.mappedTo"),
      meta: { align: "end" },
      cell: ({ row: { original: o } }) => {
        const m = mappingOf(o);
        return <MappedTo provider={provider} id={m?.externalId} name={m?.externalName} />;
      },
    }),
    col.display({
      id: "actions",
      meta: { width: "3rem", align: "end" },
      cell: ({ row: { original: o } }) => {
        const m = mappingOf(o);
        return (
          canUpdate && (
            <RowMenu
              items={[
                {
                  label: m ? t("common.edit") : t("integrations.map"),
                  icon: m ? "edit" : "link",
                  onClick: () => onEdit(o, m),
                },
                m && { label: t("integrations.unmap"), icon: "delete", danger: true, onClick: () => onRemove(m) },
              ]}
            />
          )
        );
      },
    }),
  ];
  return (
    <Section className="px-6" title={title} description={description}>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={title}
          columns={columns}
          getRowId={(o) => o.id}
          onRowClick={canUpdate ? (o) => onEdit(o, mappingOf(o)) : undefined}
          empty={
            <EmptyState
              compact
              icon={method === "addOns" ? "addOns" : method === "metrics" ? "billableMetrics" : "productCatalog"}
              title={t("integrations.noObjects")}
            />
          }
          {...list.table}
        />
      )}
    </Section>
  );
}
