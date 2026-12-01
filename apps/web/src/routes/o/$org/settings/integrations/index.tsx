import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Loader } from "@tanvo/ui/loader";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { Row, RowList } from "../-layout.tsx";
import { categories, categoryLabel, infoOf, providers } from "./-providers.ts";
import { ConnectionBadge } from "./-status.tsx";

export const Route = createFileRoute("/o/$org/settings/integrations/")({
  component: Integrations,
});

function Integrations() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const list = useQuery(IntegrationService.method.listIntegrations, { pageSize: 1000 });
  const connected = list.data?.integrations ?? [];
  const canCreate = org.can("organization:integrations:create");
  return (
    <Main>
      <PageHeader title={t("integrations.title")} description={t("integrations.hint")} />
      <div className="flex w-full max-w-5xl flex-col gap-8 px-6 pb-10">
        {list.isError ? (
          <QueryError error={list.error} retry={() => list.refetch()} />
        ) : list.isPending ? (
          <Loader compact className="min-h-32" />
        ) : (
          connected.length > 0 && (
            <Section title={t("integrations.connected")} description={t("integrations.connectedHint")}>
              <RowList>
                {connected.map((i) => {
                  const p = infoOf(i);
                  return (
                    <Row
                      key={i.id}
                      leading={<Avatar name={p?.label ?? i.name} size={32} square />}
                      title={
                        <>
                          <span className="truncate">{i.name}</span>
                          <Badge>{t(categoryLabel(i.category))}</Badge>
                          <ConnectionBadge status={i.connectionStatus} />
                        </>
                      }
                      subtitle={
                        <>
                          {p?.label} · <span className="font-mono">{i.code}</span>
                        </>
                      }
                      trailing={<Icon name="chevronRight" size={16} className="text-fg-subtle" />}
                      onClick={() =>
                        void navigate({
                          to: "/o/$org/settings/integrations/$integrationId",
                          params: { org: org.id, integrationId: i.id },
                        })
                      }
                    />
                  );
                })}
              </RowList>
            </Section>
          )
        )}

        {categories.map((c) => (
          <Section key={c.category} title={t(c.label)} description={t(c.hint)}>
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {providers
                .filter((p) => p.category === c.category)
                .map((p) => {
                  const count = connected.filter((i) => infoOf(i)?.name === p.name).length;
                  return (
                    <li key={p.name}>
                      <Card className="flex h-full flex-col gap-3">
                        <div className="flex items-center gap-3">
                          <Avatar name={p.label} size={36} square />
                          <div className="flex min-w-0 flex-1 flex-col">
                            <span className="font-medium text-fg">{p.label}</span>
                            {count > 0 && (
                              <span className="text-caption text-success-fg">
                                {t("integrations.connectedCount", { count })}
                              </span>
                            )}
                          </div>
                        </div>
                        <p className="flex-1 text-callout text-fg-muted">{t(p.description)}</p>
                        {canCreate && (
                          <div>
                            <ButtonLink
                              size="sm"
                              icon={count ? "add" : "link"}
                              to="/o/$org/settings/integrations/new"
                              params={{ org: org.id }}
                              search={{ provider: p.name }}
                            >
                              {count ? t("integrations.connectAnother") : t("integrations.connect")}
                            </ButtonLink>
                          </div>
                        )}
                      </Card>
                    </li>
                  );
                })}
            </ul>
          </Section>
        ))}
      </div>
    </Main>
  );
}
