import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { FeatureService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { useFeatureActions } from "../-actions.tsx";

export const Route = createFileRoute("/o/$org/features/$featureId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, FeatureService.method.getFeature, { featureId: params.featureId }),
  component: FeatureLayout,
});

function FeatureLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { featureId } = Route.useParams();
  const { data } = useSuspenseQuery(FeatureService.method.getFeature, { featureId });
  const f = data.feature!;
  const name = f.name || f.code;
  const { items, dialogs } = useFeatureActions(f, {
    onDeleted: () => navigate({ to: "/o/$org/features", params: { org: org.id } }),
  });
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
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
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
      {dialogs}
    </Main>
  );
}
