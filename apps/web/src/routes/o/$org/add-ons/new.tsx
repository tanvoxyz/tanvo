import { useMutation, useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { AddOnFields, addOnFieldName, addOnOf, addOnValues, useAddOnForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/add-ons/new")({
  validateSearch: (s: Record<string, unknown>): { from?: string } =>
    typeof s.from === "string" && s.from ? { from: s.from } : {},
  loaderDeps: ({ search }) => ({ from: search.from }),
  loader: ({ context, params, deps }) =>
    deps.from
      ? ensure(context.queryClient, params.org, AddOnService.method.getAddOn, { addOnId: deps.from })
      : undefined,
  component: NewAddOn,
});

function NewAddOn() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { from } = Route.useSearch();
  const source = useQuery(AddOnService.method.getAddOn, { addOnId: from ?? "" }, { enabled: !!from }).data?.addOn;
  const server = useServerErrors(addOnFieldName);
  const createAddOn = useMutation(AddOnService.method.createAddOn, { meta: { silent: true } });
  const [initial] = useState(() => {
    const v = addOnValues(source);
    return source ? { ...v, code: `${v.code}_copy` } : v;
  });
  const form = useAddOnForm(initial, async (v) => {
    try {
      const res = await createAddOn.mutateAsync({ addOn: addOnOf(v) });
      toast(t("addOns.created"), { type: "success" });
      await navigate({ to: "/o/$org/add-ons/$addOnId", params: { org: org.id, addOnId: res.addOn?.id ?? "" } });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/add-ons", params: { org: org.id } });
  const title = source ? t("addOns.duplicate") : t("addOns.new");
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={title}
        description={t("addOns.formDescription")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/add-ons" params={{ org: org.id }}>
                {t("addOns.title")}
              </Link>,
              title,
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
        <AddOnFields form={form} editing={false} />
      </FormPage>
    </ServerErrors>
  );
}
