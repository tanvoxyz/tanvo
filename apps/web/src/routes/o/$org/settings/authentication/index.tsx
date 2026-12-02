import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type SsoConnection, SsoConnectionService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { AuthenticationMethod, OrganizationService } from "@tanvo/proto/tanvo/organization/v1/organization_pb";
import { Badge } from "@tanvo/ui/badge";
import { Section } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Loader } from "@tanvo/ui/loader";
import { RowMenu } from "@tanvo/ui/menu";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { Row, RowList } from "../-layout.tsx";
import { providerKey, providerName } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/authentication/")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, OrganizationService.method.getOrganization, {}),
  component: Authentication,
});

const methods = [
  { value: AuthenticationMethod.EMAIL_PASSWORD, key: "methodPassword", icon: "mail" },
  { value: AuthenticationMethod.GOOGLE_OAUTH, key: "methodGoogle", icon: "globe" },
  { value: AuthenticationMethod.OKTA, key: "methodOkta", icon: "lock" },
  { value: AuthenticationMethod.ENTRA_ID, key: "methodEntra", icon: "lock" },
  { value: AuthenticationMethod.OIDC, key: "methodOidc", icon: "lock" },
] as const;

function Authentication() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data } = useSuspenseQuery(OrganizationService.method.getOrganization, {});
  const o = data.organization!;
  const sso = useQuery(SsoConnectionService.method.listSsoConnections, { pageSize: 100 });
  const update = useMutation(OrganizationService.method.updateOrganization);
  const remove = useMutation(SsoConnectionService.method.deleteSsoConnection);
  const [deleting, setDeleting] = useState<SsoConnection | null>(null);
  const canUpdate = org.can("authentication_methods:update");
  const canSetMethods = canUpdate && org.can("organization:update");
  const toggle = async (m: AuthenticationMethod, on: boolean) => {
    const next = on ? [...o.authenticationMethods, m] : o.authenticationMethods.filter((x) => x !== m);
    await update.mutateAsync({
      organization: { id: o.id, authenticationMethods: next },
      updateMask: { paths: ["authentication_methods"] },
    });
    await queryClient.invalidateQueries();
    toast(t("common.saved"), { type: "success" });
  };
  const add = canUpdate && (
    <ButtonLink to="/o/$org/settings/authentication/new" params={{ org: org.id }} size="sm" icon="add">
      {t("team.newSso")}
    </ButtonLink>
  );
  const connections = sso.data?.ssoConnections ?? [];
  return (
    <Main>
      <PageHeader title={t("team.authentication")} description={t("team.authenticationHint")} />
      <div className="flex w-full max-w-4xl flex-col gap-8 px-6 pb-10">
        <Section title={t("team.methods")} description={t("team.methodsHint")}>
          <RowList>
            {methods.map((m) => {
              const on = o.authenticationMethods.includes(m.value);
              const last = on && o.authenticationMethods.length === 1;
              return (
                <Row
                  key={m.value}
                  leading={<Icon name={m.icon} size={18} className="text-fg-muted" />}
                  title={t(`team.${m.key}`)}
                  subtitle={t(`team.${m.key}Hint`)}
                  trailing={
                    <Switch
                      aria-label={t(`team.${m.key}`)}
                      checked={on}
                      disabled={!canSetMethods || last || update.isPending}
                      onCheckedChange={(v) => void toggle(m.value, v)}
                    />
                  }
                />
              );
            })}
          </RowList>
        </Section>

        <Section
          title={t("team.ssoConnections")}
          description={t("team.ssoConnectionsHint")}
          actions={connections.length > 0 && add}
        >
          {sso.isError ? (
            <QueryError error={sso.error} retry={() => sso.refetch()} className="mx-0" />
          ) : sso.isPending ? (
            <Loader compact className="min-h-20" />
          ) : connections.length === 0 ? (
            <EmptyState
              compact
              icon="security"
              title={t("team.noSso")}
              description={t("team.noSsoHint")}
              actions={add}
            />
          ) : (
            <RowList>
              {connections.map((c) => {
                const p = providerName(c.provider);
                return (
                  <Row
                    key={c.id}
                    leading={<Icon name="lock" size={18} className="text-fg-muted" />}
                    title={
                      <>
                        <span className="font-mono">{c.domain}</span>
                        <Badge>{t(`team.provider${providerKey[p]}`)}</Badge>
                      </>
                    }
                    subtitle={
                      c.additionalDomains.length
                        ? t("team.alsoDomains", { domains: c.additionalDomains.join(", ") })
                        : t("team.defaultRoleIs", { role: c.defaultRoleCode })
                    }
                    onClick={() =>
                      navigate({
                        to: "/o/$org/settings/authentication/$connectionId",
                        params: { org: org.id, connectionId: c.id },
                      })
                    }
                    trailing={
                      canUpdate && (
                        <RowMenu
                          items={[
                            {
                              label: t("common.delete"),
                              icon: "delete",
                              danger: true,
                              onClick: () => setDeleting(c),
                            },
                          ]}
                        />
                      )
                    }
                  />
                );
              })}
            </RowList>
          )}
        </Section>
      </div>
      <Confirm
        open={!!deleting}
        onOpenChange={(v) => !v && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.domain ?? "" })}
        description={t("team.deleteSsoHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ ssoConnectionId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}
