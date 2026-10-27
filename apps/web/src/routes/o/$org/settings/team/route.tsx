import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Outlet } from "@tanstack/react-router";
import { type Invite, MemberService } from "@tanvo/proto/tanvo/access/v1/member_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FormDialog } from "../-layout.tsx";
import { RolePicker, useRoles } from "./-roles.tsx";

export const Route = createFileRoute("/o/$org/settings/team")({
  component: Team,
});

function Team() {
  const t = useT();
  const org = useOrg();
  const params = { org: org.id };
  const [inviting, setInviting] = useState(false);
  const [invited, setInvited] = useState<Invite | null>(null);
  return (
    <Main>
      <PageHeader
        title={t("team.title")}
        description={t("team.description")}
        actions={
          org.can("organization:members:create") && (
            <Button variant="primary" icon="add" onClick={() => setInviting(true)}>
              {t("team.invite")}
            </Button>
          )
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/settings/team", params, label: t("team.members"), exact: true },
          { to: "/o/$org/settings/team/invitations", params, label: t("team.invitations") },
          { to: "/o/$org/settings/team/roles", params, label: t("team.roles"), hidden: !org.can("roles:read") },
        ]}
      />
      <Outlet />
      {inviting && (
        <InviteDialog
          onClose={() => setInviting(false)}
          onInvited={(i) => {
            setInviting(false);
            setInvited(i);
          }}
        />
      )}
      {invited && <InvitedDialog invite={invited} onClose={() => setInvited(null)} />}
    </Main>
  );
}

function InviteDialog({ onClose, onInvited }: { onClose: () => void; onInvited: (i: Invite) => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const { roles } = useRoles();
  const create = useMutation(MemberService.method.createInvite, { meta: { silent: true } });
  const form = useAppForm({
    defaultValues: { email: "", roleIds: [] as string[] },
    onSubmit: async ({ value: v }) => {
      try {
        const res = await create.mutateAsync({ invite: { email: v.email.trim(), roleIds: v.roleIds } });
        await queryClient.invalidateQueries();
        if (res.invite) onInvited(res.invite);
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  return (
    <ServerErrors value={errors.value}>
      <FormDialog
        id="invite-form"
        title={t("team.invite")}
        description={t("team.inviteHint")}
        onClose={onClose}
        onSubmit={() => void form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="invite-form">{t("team.sendInvite")}</form.SubmitButton>
          </form.AppForm>
        }
      >
        <form.AppField name="email" validators={{ onBlur: z.email(t("team.emailInvalid")) }}>
          {(f) => <f.TextField label={t("common.email")} type="email" autoFocus />}
        </form.AppField>
        <form.Field
          name="roleIds"
          validators={{ onSubmit: ({ value }) => (value.length ? undefined : t("team.roleRequired")) }}
        >
          {(f) => (
            <Field label={t("team.roles")} error={f.state.meta.errors[0] as string | undefined}>
              {roles.length ? (
                <RolePicker roles={roles} value={f.state.value} onChange={f.handleChange} />
              ) : (
                <span className="text-callout text-fg-muted">{t("team.noRolesAccess")}</span>
              )}
            </Field>
          )}
        </form.Field>
      </FormDialog>
    </ServerErrors>
  );
}

function InvitedDialog({ invite, onClose }: { invite: Invite; onClose: () => void }) {
  const t = useT();
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("team.invited")}
      description={t("team.invitedHint", { email: invite.email })}
      footer={<DialogClose>{t("common.close")}</DialogClose>}
    >
      <div className="flex flex-col gap-4">
        <Field label={t("team.inviteLink")}>
          <CopyValue value={invite.acceptUrl} className="w-full" />
        </Field>
        {invite.expiresAt && (
          <Callout tone="info">
            {t("team.inviteExpires")} <DateTime value={dateOf(invite.expiresAt)} time />
          </Callout>
        )}
      </div>
    </Dialog>
  );
}
