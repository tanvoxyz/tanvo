import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { IntegrationCategory } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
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
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { useStartOauth } from "../-oauth.ts";
import { categoryLabel, infoOf } from "../-providers.ts";
import { ConnectionBadge } from "../-status.tsx";
import { useIntegration } from "./-integration.ts";

export const Route = createFileRoute("/o/$org/settings/integrations/$integrationId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, IntegrationService.method.getIntegration, {
      integrationId: params.integrationId,
    }),
  component: IntegrationLayout,
});

function IntegrationLayout() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const i = useIntegration();
  const p = infoOf(i);
  const { integrationId } = Route.useParams();
  const [deleting, setDeleting] = useState(false);
  const remove = useMutation(IntegrationService.method.deleteIntegration);
  const oauth = useStartOauth();
  const params = { org: org.id, integrationId };
  const base = "/o/$org/settings/integrations/$integrationId";
  const canUpdate = org.can("organization:integrations:update");
  const canDelete = org.can("organization:integrations:delete");
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/integrations" params={{ org: org.id }}>
                {t("integrations.title")}
              </Link>,
              i.name,
            ]}
          />
        }
        avatar={<Avatar name={p?.label ?? i.name} size={44} square />}
        title={i.name}
        badges={
          <>
            <Badge>{t(categoryLabel(i.category))}</Badge>
            <ConnectionBadge status={i.connectionStatus} />
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span>{p?.label}</span>
            <CopyValue value={i.code} />
            {i.createdAt && <span>{t("integrations.connectedOn", { date: f.date(dateOf(i.createdAt)!) })}</span>}
          </span>
        }
        actions={
          <>
            {p?.oauth && canUpdate && (
              <Button icon="refresh" loading={oauth.pending} onClick={() => void oauth.run(org.id, i.id)}>
                {t("integrations.reconnect")}
              </Button>
            )}
            {canDelete && (
              <Menu
                trigger={<Button icon="more" aria-label={t("common.more")} />}
                items={[
                  {
                    label: t("integrations.disconnect"),
                    icon: "delete",
                    danger: true,
                    onClick: () => setDeleting(true),
                  },
                ]}
              />
            )}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: base, params, label: t("integrations.tabSettings"), exact: true },
          { to: `${base}/mappings`, params, label: t("integrations.tabMappings"), hidden: !p?.mappings },
          { to: `${base}/items`, params, label: t("integrations.tabItems"), hidden: !p?.items },
        ]}
      />
      <Outlet />
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("integrations.disconnectTitle", { name: i.name })}
        description={t(
          i.category === IntegrationCategory.PAYMENT
            ? "integrations.disconnectPaymentHint"
            : "integrations.disconnectHint",
        )}
        confirmLabel={t("integrations.disconnect")}
        onConfirm={async () => {
          await remove.mutateAsync({ integrationId });
          toast(t("integrations.disconnected"), { type: "success" });
          await navigate({ to: "/o/$org/settings/integrations", params: { org: org.id } });
          await queryClient.invalidateQueries();
        }}
      />
    </Main>
  );
}
