import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { AddOnFields, addOnChanges, addOnFieldName, addOnOf, addOnValues, useAddOnForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/add-ons/$addOnId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, AddOnService.method.getAddOn, { addOnId: params.addOnId }),
  component: EditAddOn,
});

function EditAddOn() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { addOnId } = Route.useParams();
  const { data } = useSuspenseQuery(AddOnService.method.getAddOn, { addOnId });
  const a = data.addOn!;
  const initial = useMemo(() => addOnValues(a), [a]);
  const server = useServerErrors(addOnFieldName);
  const update = useMutation(AddOnService.method.updateAddOn, { meta: { silent: true } });
  const params = { org: org.id, addOnId };
  const back = () => navigate({ to: "/o/$org/add-ons/$addOnId", params });
  const form = useAddOnForm(initial, async (v) => {
    const paths = addOnChanges(initial, v);
    if (paths.length === 0) return void back();
    try {
      await update.mutateAsync({ addOn: addOnOf(v, a.id), updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("addOns.updated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("addOns.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/add-ons" params={{ org: org.id }}>
                {t("addOns.title")}
              </Link>,
              <Link key="addOn" to="/o/$org/add-ons/$addOnId" params={params}>
                {a.name}
              </Link>,
              t("common.edit"),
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
              <form.SubmitButton>{t("common.save")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <AddOnFields form={form} editing />
      </FormPage>
    </ServerErrors>
  );
}
