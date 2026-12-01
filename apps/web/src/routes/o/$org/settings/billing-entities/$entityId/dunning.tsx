import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { DunningCampaignService } from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { Badge } from "@tanvo/ui/badge";
import { Section } from "@tanvo/ui/card";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Loader } from "@tanvo/ui/loader";
import { Money } from "@tanvo/ui/money";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { useEntity, useUpdateEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/dunning")({
  component: EntityDunning,
});

function EntityDunning() {
  const t = useT();
  const org = useOrg();
  const e = useEntity();
  const update = useUpdateEntity();
  const campaigns = useQuery(DunningCampaignService.method.listDunningCampaigns, { pageSize: 1000 });
  const canUpdate = org.can("billing_entities:update") && !e.archivedAt;
  const list = campaigns.data?.dunningCampaigns ?? [];
  return (
    <div className="flex w-full max-w-4xl flex-col gap-8 px-6 py-6">
      <Section title={t("settings.entityDunning")} description={t("settings.entityDunningHint")}>
        {campaigns.isPending ? (
          <Loader compact className="min-h-32" />
        ) : list.length === 0 ? (
          <EmptyState
            compact
            icon="dunning"
            title={t("dunning.empty")}
            description={t("dunning.emptyHint")}
            actions={
              org.can("dunning_campaigns:create") && (
                <ButtonLink to="/o/$org/settings/dunning/new" params={{ org: org.id }} size="sm" icon="add">
                  {t("dunning.new")}
                </ButtonLink>
              )
            }
          />
        ) : (
          <RadioGroup
            cards
            aria-label={t("settings.entityDunning")}
            value={e.appliedDunningCampaignId}
            onValueChange={(id) =>
              void update.run(e.id, { appliedDunningCampaignId: id || undefined }, ["applied_dunning_campaign_id"])
            }
            options={[
              {
                value: "",
                label: t("settings.noDunning"),
                description: t("settings.noDunningHint"),
                disabled: !canUpdate || update.pending,
              },
              ...list.map((c) => ({
                value: c.id,
                label: (
                  <span className="flex items-center gap-2">
                    {c.name}
                    {c.appliedToOrganization && <Badge tone="accent">{t("common.default")}</Badge>}
                  </span>
                ),
                description: (
                  <span className="flex flex-wrap gap-x-3 gap-y-1">
                    <span>
                      {t("dunning.attempts", { count: c.maxAttempts })} ·{" "}
                      {t("dunning.every", { count: c.daysBetweenAttempts })}
                    </span>
                    {c.thresholds.map((th) =>
                      th.amount ? <Money key={th.id} amount={th.amount.amount} currency={th.amount.currency} /> : null,
                    )}
                  </span>
                ),
                disabled: !canUpdate || update.pending,
              })),
            ]}
          />
        )}
      </Section>
    </div>
  );
}
