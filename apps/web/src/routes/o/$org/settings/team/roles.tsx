import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { MemberService, type Role } from "@tanvo/proto/tanvo/access/v1/member_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Checkbox } from "@tanvo/ui/checkbox";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm, DialogClose, Sheet } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Toolbar } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { RowMenu } from "../-layout.tsx";
import { changedPaths, str } from "../-lib.ts";
import { isAdmin, useRoles } from "./-roles.tsx";

export const Route = createFileRoute("/o/$org/settings/team/roles")({
  component: Roles,
});

function Roles() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { roles, loading } = useRoles();
  const [editing, setEditing] = useState<Role | "new" | null>(null);
  const [deleting, setDeleting] = useState<Role | null>(null);
  const remove = useMutation(MemberService.method.deleteRole);
  const canUpdate = org.can("roles:update");
  const canDelete = org.can("roles:delete");
  const catalog = useMemo(
    () => [...new Set([...roles.flatMap((r) => r.permissions), ...org.access.permissions])].sort(),
    [roles, org.access.permissions],
  );
  const col = columnsOf<Role>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: r } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="flex items-center gap-2 truncate font-medium text-fg">
              {r.name}
              {r.builtIn && <Badge tone={isAdmin(r) ? "violet" : "neutral"}>{t("team.builtIn")}</Badge>}
            </span>
            <span className="truncate font-mono text-caption text-fg-subtle">{r.code}</span>
          </span>
        ),
      }),
      col.accessor("description", {
        header: t("common.description"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((r) => r.permissions.length, {
        id: "permissions",
        header: t("team.permissions"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <span className="tabular-nums">{c.getValue()}</span>,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: r } }) =>
          !r.builtIn && (
            <RowMenu
              items={[
                canUpdate && { label: t("common.edit"), icon: "edit", onClick: () => setEditing(r) },
                canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(r) },
              ]}
            />
          ),
      }),
    ],
    [col, t, canUpdate, canDelete],
  );
  return (
    <>
      <Toolbar
        className="pt-4"
        actions={
          org.can("roles:create") && (
            <Button variant="primary" size="sm" icon="add" onClick={() => setEditing("new")}>
              {t("team.newRole")}
            </Button>
          )
        }
      >
        <p className="text-callout text-fg-muted">{t("team.rolesHint")}</p>
      </Toolbar>
      <DataTable
        aria-label={t("team.roles")}
        columns={columns}
        data={roles}
        loading={loading}
        getRowId={(r) => r.id}
        onRowClick={(r) => setEditing(r)}
      />
      {editing && (
        <RoleSheet
          key={editing === "new" ? "new" : editing.id}
          role={editing === "new" ? undefined : editing}
          catalog={catalog}
          readOnly={editing !== "new" && (editing.builtIn || !canUpdate)}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("team.deleteRoleHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ roleId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </>
  );
}

/** Permissions grouped by resource: `a:b:read` is the action read of the resource a:b. */
function groupPermissions(perms: string[]): [string, string[]][] {
  const groups = new Map<string, string[]>();
  for (const p of perms) {
    const i = p.lastIndexOf(":");
    const resource = i > 0 ? p.slice(0, i) : p;
    groups.set(resource, [...(groups.get(resource) ?? []), p]);
  }
  return [...groups];
}

const fields = { name: "name", description: "description", permissions: "permissions" } as const;

function RoleSheet({
  role,
  catalog,
  readOnly,
  onClose,
}: {
  role?: Role;
  catalog: string[];
  readOnly: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const [filter, setFilter] = useState("");
  const create = useMutation(MemberService.method.createRole, { meta: { silent: true } });
  const update = useMutation(MemberService.method.updateRole, { meta: { silent: true } });
  const initial = {
    code: role?.code ?? "",
    name: role?.name ?? "",
    description: role?.description ?? "",
    permissions: [...(role?.permissions ?? [])].sort(),
  };
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const values = { name: str(v.name), description: str(v.description), permissions: v.permissions };
      try {
        if (role) {
          const paths = changedPaths(initial, { ...v, permissions: [...v.permissions].sort() }, fields);
          if (paths.length) await update.mutateAsync({ role: { ...values, id: role.id }, updateMask: { paths } });
        } else {
          await create.mutateAsync({ role: { ...values, code: str(v.code) } });
        }
        await queryClient.invalidateQueries();
        toast(t(role ? "common.saved" : "team.roleCreated"), { type: "success" });
        onClose();
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const groups = groupPermissions(catalog.filter((p) => p.includes(filter.trim().toLowerCase())));
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      width="lg"
      title={role ? role.name : t("team.newRole")}
      description={readOnly && role?.builtIn ? t("team.builtInHint") : undefined}
      footer={
        readOnly ? (
          <DialogClose>{t("common.close")}</DialogClose>
        ) : (
          <>
            <DialogClose />
            <form.AppForm>
              <form.SubmitButton form="role-form">{role ? t("common.save") : t("common.create")}</form.SubmitButton>
            </form.AppForm>
          </>
        )
      }
    >
      <ServerErrors value={errors.value}>
        <form
          id="role-form"
          noValidate
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            void form.handleSubmit();
          }}
        >
          <fieldset disabled={readOnly} className="flex min-w-0 flex-col gap-4">
            <FieldRow>
              <form.AppField name="name" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
                {(f) => <f.TextField label={t("common.name")} disabled={readOnly} />}
              </form.AppField>
              <form.AppField
                name="code"
                validators={
                  role ? undefined : { onBlur: z.string().regex(/^[a-z][a-z0-9_]{0,99}$/, t("team.roleCodeInvalid")) }
                }
              >
                {(f) => <f.TextField label={t("common.code")} mono disabled={!!role} />}
              </form.AppField>
            </FieldRow>
            <form.AppField name="description">
              {(f) => <f.TextField label={t("common.description")} optional disabled={readOnly} />}
            </form.AppField>
          </fieldset>
          <form.Field name="permissions">
            {(f) => (
              <Field
                label={t("team.permissions")}
                aside={<span className="text-caption text-fg-muted tabular-nums">{f.state.value.length}</span>}
              >
                <div className="flex flex-col gap-3">
                  <Input
                    size="sm"
                    icon="search"
                    value={filter}
                    onChange={(e) => setFilter(e.target.value)}
                    placeholder={t("team.searchPermissions")}
                    aria-label={t("team.searchPermissions")}
                  />
                  <div className="divide-y divide-divider rounded-md border border-border">
                    {groups.map(([resource, perms]) => {
                      const all = perms.every((p) => f.state.value.includes(p));
                      return (
                        <div key={resource} className="flex flex-col gap-2 px-3 py-2.5 sm:flex-row sm:items-start">
                          <div className="w-56 shrink-0">
                            <Checkbox
                              label={<span className="font-mono text-caption">{resource}</span>}
                              checked={all}
                              disabled={readOnly}
                              onCheckedChange={(on) =>
                                f.handleChange(
                                  on
                                    ? [...new Set([...f.state.value, ...perms])]
                                    : f.state.value.filter((p) => !perms.includes(p)),
                                )
                              }
                            />
                          </div>
                          <div className="flex flex-wrap gap-x-4 gap-y-2">
                            {perms.map((p) => (
                              <Checkbox
                                key={p}
                                label={<span className="text-caption">{p.slice(resource.length + 1) || p}</span>}
                                checked={f.state.value.includes(p)}
                                disabled={readOnly}
                                onCheckedChange={(on) =>
                                  f.handleChange(on ? [...f.state.value, p] : f.state.value.filter((x) => x !== p))
                                }
                              />
                            ))}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </Field>
            )}
          </form.Field>
        </form>
      </ServerErrors>
    </Sheet>
  );
}
