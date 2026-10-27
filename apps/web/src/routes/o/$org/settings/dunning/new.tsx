import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { DunningCampaignService } from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { CampaignFields, campaignOf, campaignValues, useCampaignForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/dunning/new")({
  component: NewCampaign,
});

function NewCampaign() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const server = useServerErrors();
  const create = useMutation(DunningCampaignService.method.createDunningCampaign, { meta: { silent: true } });
  const [initial] = useState(() => campaignValues());
  const back = () => navigate({ to: "/o/$org/settings/dunning", params: { org: org.id } });
  const form = useCampaignForm(initial, async (v) => {
    try {
      await create.mutateAsync({ dunningCampaign: campaignOf(v) });
      await queryClient.invalidateQueries();
      toast(t("dunning.created"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("dunning.new")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/dunning" params={{ org: org.id }}>
                {t("dunning.title")}
              </Link>,
              t("dunning.new"),
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            <form.AppForm>
              <form.SubmitButton>{t("common.create")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <CampaignFields form={form} editing={false} />
      </FormPage>
    </ServerErrors>
  );
}
