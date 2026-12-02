import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { DateTime, Money } from "@tanvo/ui/money";
import { Breadcrumbs, Code, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { ActivityLogs, orDash, useTaxItems } from "../plans/-kit.tsx";
import { useAddOnActions } from "./-actions.tsx";

export const Route = createFileRoute("/o/$org/add-ons/$addOnId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, AddOnService.method.getAddOn, { addOnId: params.addOnId }),
  component: AddOnPage,
});

function AddOnPage() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const taxes = useTaxItems();
  const { addOnId } = Route.useParams();
  const { data } = useSuspenseQuery(AddOnService.method.getAddOn, { addOnId });
  const a = data.addOn!;
  const { items, dialogs } = useAddOnActions(a, {
    onDeleted: () => navigate({ to: "/o/$org/add-ons", params: { org: org.id } }),
  });
  const params = { org: org.id, addOnId };
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/add-ons" params={{ org: org.id }}>
                {t("addOns.title")}
              </Link>,
              a.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="addOns" size={22} />
          </span>
        }
        title={a.name}
        description={<CopyValue value={a.code} />}
        actions={
          <>
            {org.can("addons:update") && (
              <ButtonLink to="/o/$org/add-ons/$addOnId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
          </>
        }
      />
      <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
        <Section title={t("addOns.sectionPrice")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                {
                  label: t("addOns.amount"),
                  value: <Money amount={a.amount?.amount} currency={a.amount?.currency ?? ""} />,
                },
                { label: t("plans.invoiceDisplayName"), value: orDash(a.invoiceDisplayName) },
                {
                  label: t("plans.taxes"),
                  value: a.taxIds.length ? (
                    <span className="flex flex-wrap gap-1">
                      {a.taxIds.map((id) => (
                        <Badge key={id}>{taxes.byId.get(id)?.label ?? id}</Badge>
                      ))}
                    </span>
                  ) : undefined,
                },
                a.description ? { label: t("common.description"), value: a.description } : null,
              ]}
            />
          </Card>
        </Section>
        <Card>
          <DescriptionList
            items={[
              { label: t("common.code"), value: <Code>{a.code}</Code> },
              { label: t("common.id"), value: <span className="font-mono text-caption">{a.id}</span> },
              { label: t("common.createdAt"), value: <DateTime value={dateOf(a.createdAt)} time /> },
              { label: t("common.updatedAt"), value: <DateTime value={dateOf(a.updatedAt)} time /> },
            ]}
          />
        </Card>
        {org.can("audit_logs:read") && (
          <Section title={t("plans.activity.title")} className="lg:col-span-2">
            <ActivityLogs resourceType="add_on" resourceId={a.id} />
          </Section>
        )}
      </div>
      {dialogs}
    </Main>
  );
}
