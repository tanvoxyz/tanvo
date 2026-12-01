import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { FeatureService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";

export const Route = createFileRoute("/o/$org/features/$featureId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, FeatureService.method.getFeature, { featureId: params.featureId }),
  component: FeatureLayout,
});

function FeatureLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { featureId } = Route.useParams();
  const { data } = useSuspenseQuery(FeatureService.method.getFeature, { featureId });
  const f = data.feature!;
  const name = f.name || f.code;
  const [deleting, setDeleting] = useState(false);
  const del = useMutation(FeatureService.method.deleteFeature);
  const params = { org: org.id, featureId };
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/features" params={{ org: org.id }}>
                {t("features.title")}
              </Link>,
              name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="features" size={22} />
          </span>
        }
        title={name}
        description={<CopyValue value={f.code} />}
        actions={
          <>
            {org.can("features:update") && (
              <ButtonLink to="/o/$org/features/$featureId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {org.can("features:delete") && (
              <Menu
                trigger={<Button icon="more" aria-label={t("common.more")} />}
                items={[{ label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) }]}
              />
            )}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/features/$featureId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/features/$featureId/activity",
            params,
            label: t("plans.activity.title"),
            hidden: !org.can("audit_logs:read"),
          },
        ]}
      />
      <Outlet />
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("common.deleteTitle", { name })}
        description={t("features.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ featureId: f.id });
          await queryClient.invalidateQueries();
          toast(t("features.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/features", params: { org: org.id } });
        }}
      />
    </Main>
  );
}
