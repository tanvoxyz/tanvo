// A new organization in Tanvo Cloud (cloud §12): its name and its region,
// the nearest preselected. The control plane places it in a cell of the
// region and makes the member its admin.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { AccountService } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { useT } from "@tanvo/ui/i18n";
import { useEffect, useRef, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { fetchCapabilities, regionLabel, useNearestRegion } from "~/lib/cloud.tsx";

export const Route = createFileRoute("/_auth/organizations/new")({
  head: () => ({ meta: [{ title: "New organization · Tanvo" }] }),
  loader: async ({ context, location }) => {
    const caps = await fetchCapabilities(context.queryClient);
    if (!caps.cloud) throw redirect({ to: "/" });
    // The regions are told to a signed-in member only.
    if (caps.regions.length === 0) throw redirect({ to: "/sign-in", search: { redirect: location.href } });
    return caps;
  },
  component: NewOrganization,
});

function NewOrganization() {
  const t = useT();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { regions } = Route.useLoaderData();
  const nearest = useNearestRegion(regions);
  // One request ID per page, so that a retry returns the same organization.
  const [requestId] = useState(() => crypto.randomUUID());
  const createOrg = useMutation(AccountService.method.createOrganization, { meta: { silent: true } });
  const server = useServerErrors((path) => path);
  const form = useAppForm({
    defaultValues: { name: "", region: nearest ?? "" },
    onSubmit: async ({ value }) => {
      try {
        const res = await createOrg.mutateAsync({ name: value.name.trim(), region: value.region, requestId });
        await queryClient.invalidateQueries();
        await navigate({ to: "/o/$org", params: { org: res.organization?.id ?? "" } });
      } catch (err) {
        server.capture(err);
      }
    },
  });
  // The nearest region replaces the default until the member picks one.
  const preset = useRef(nearest);
  useEffect(() => {
    if (!nearest || form.getFieldValue("region") !== preset.current) return;
    preset.current = nearest;
    form.setFieldValue("region", nearest);
  }, [nearest, form]);
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title-1 text-fg">{t("cloud.newOrganization")}</h1>
        <p className="text-callout text-fg-muted">{t("cloud.newOrganizationHint")}</p>
      </div>
      <ServerErrors value={server.value}>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            form.handleSubmit();
          }}
        >
          <form.AppField name="name" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
            {(f) => <f.TextField label={t("auth.organizationName")} autoComplete="organization" required />}
          </form.AppField>
          <form.AppField name="region">
            {(f) => (
              <f.SelectField
                label={t("cloud.region")}
                description={t("cloud.regionHint")}
                options={regions.map((r) => ({ value: r.code, label: regionLabel(r) }))}
              />
            )}
          </form.AppField>
          <form.AppForm>
            <form.SubmitButton size="lg" className="mt-1 w-full">
              {t("cloud.createOrganization")}
            </form.SubmitButton>
          </form.AppForm>
        </form>
      </ServerErrors>
    </div>
  );
}
