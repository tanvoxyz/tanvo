import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { DunningCampaignService } from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { Button } from "@tanvo/ui/button";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { CampaignFields, campaignChanges, campaignOf, campaignValues, useCampaignForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/dunning/$campaignId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, DunningCampaignService.method.getDunningCampaign, {
      dunningCampaignId: params.campaignId,
    }),
  component: EditCampaign,
});

function EditCampaign() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { campaignId } = Route.useParams();
  const { data } = useSuspenseQuery(DunningCampaignService.method.getDunningCampaign, {
    dunningCampaignId: campaignId,
  });
  const c = data.dunningCampaign!;
  const server = useServerErrors();
  const update = useMutation(DunningCampaignService.method.updateDunningCampaign, { meta: { silent: true } });
  const remove = useMutation(DunningCampaignService.method.deleteDunningCampaign);
  const [deleting, setDeleting] = useState(false);
  const initial = useMemo(() => campaignValues(c), [c]);
  const canUpdate = org.can("dunning_campaigns:update");
  const back = () => navigate({ to: "/o/$org/settings/dunning", params: { org: org.id } });
  const form = useCampaignForm(initial, async (v) => {
    const paths = campaignChanges(initial, v);
    try {
      if (paths.length) await update.mutateAsync({ dunningCampaign: campaignOf(v, c.id), updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("common.saved"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={c.name}
        description={t("dunning.usedBy", { count: c.customersCount })}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/dunning" params={{ org: org.id }}>
                {t("dunning.title")}
              </Link>,
              c.name,
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            {org.can("dunning_campaigns:delete") && (
              <Button variant="danger" icon="delete" className="mr-auto" onClick={() => setDeleting(true)}>
                {t("common.delete")}
              </Button>
            )}
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            {canUpdate && (
              <form.AppForm>
                <form.SubmitButton>{t("common.save")}</form.SubmitButton>
              </form.AppForm>
            )}
          </>
        }
      >
        <CampaignFields form={form} editing />
      </FormPage>
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("common.deleteTitle", { name: c.name })}
        description={t("dunning.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await remove.mutateAsync({ dunningCampaignId: c.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          await back();
        }}
      />
    </ServerErrors>
  );
}
