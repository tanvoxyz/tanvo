import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet } from "@tanstack/react-router";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { useEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, BillingEntityService.method.getBillingEntity, {
      billingEntityId: params.entityId,
    }),
  component: BillingEntityLayout,
});

function BillingEntityLayout() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const queryClient = useQueryClient();
  const e = useEntity();
  const { entityId } = Route.useParams();
  const [archiving, setArchiving] = useState(false);
  const archive = useMutation(BillingEntityService.method.archiveBillingEntity);
  const name = e.name || e.code;
  const params = { org: org.id, entityId };
  const base = "/o/$org/settings/billing-entities/$entityId";
  const canArchive = org.can("billing_entities:delete") && !e.isDefault && !e.archivedAt;
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/billing-entities" params={{ org: org.id }}>
                {t("settings.billingEntities")}
              </Link>,
              name,
            ]}
          />
        }
        avatar={<Avatar name={name} src={e.logoUrl || undefined} size={44} square />}
        title={name}
        badges={
          <>
            {e.isDefault && <Badge tone="accent">{t("common.default")}</Badge>}
            {e.archivedAt ? (
              <Badge dot>{t("settings.archived")}</Badge>
            ) : (
              <Badge tone="success" dot>
                {t("settings.active")}
              </Badge>
            )}
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <CopyValue value={e.code} />
            {e.createdAt && <span>{t("settings.createdOn", { date: f.date(dateOf(e.createdAt)!) })}</span>}
          </span>
        }
        actions={
          <>
            {org.can("billing_entities:update") && !e.archivedAt && (
              <ButtonLink to="/o/$org/settings/billing-entities/$entityId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {canArchive && (
              <Menu
                trigger={<Button icon="more" aria-label={t("common.more")} />}
                items={[
                  { label: t("settings.archive"), icon: "delete", danger: true, onClick: () => setArchiving(true) },
                ]}
              />
            )}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: base, params, label: t("common.overview"), exact: true },
          { to: `${base}/invoicing`, params, label: t("settings.tabInvoicing") },
          { to: `${base}/emails`, params, label: t("settings.tabEmails") },
          { to: `${base}/taxes`, params, label: t("settings.taxes"), hidden: !org.can("organization:taxes:read") },
          {
            to: `${base}/sections`,
            params,
            label: t("settings.customSections"),
            hidden: !org.can("invoice_custom_sections:read"),
          },
          { to: `${base}/dunning`, params, label: t("dunning.title"), hidden: !org.can("dunning_campaigns:read") },
        ]}
      />
      <Outlet />
      <Confirm
        open={archiving}
        onOpenChange={setArchiving}
        danger
        title={t("settings.archiveTitle", { name })}
        description={t("settings.archiveHint")}
        confirmLabel={t("settings.archive")}
        onConfirm={async () => {
          await archive.mutateAsync({ billingEntityId: entityId });
          await queryClient.invalidateQueries();
          toast(t("settings.entityArchived"), { type: "success" });
        }}
      />
    </Main>
  );
}
