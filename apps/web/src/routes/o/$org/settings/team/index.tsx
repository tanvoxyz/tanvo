import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type ListMembershipsResponse,
  MemberService,
  type Membership,
  MembershipStatus,
} from "@tanvo/proto/tanvo/access/v1/member_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useCallback, useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { RowMenu } from "../-layout.tsx";
import { quote } from "../-lib.ts";
import { isAdmin, RoleBadges, RolesDialog, useRoles } from "./-roles.tsx";

type Search = { q?: string; role?: string };

export const Route = createFileRoute("/o/$org/settings/team/")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    role: typeof s.role === "string" && s.role ? s.role : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, MemberService.method.listMemberships, {
      search: deps.q,
      filter: roleFilter(deps.role),
    }),
  component: Members,
});

const rows = (r: ListMembershipsResponse) => r.memberships;

/** The filter of the members list for a role filter. */
const roleFilter = (role?: string) => (role ? `role_id = ${quote(role)}` : undefined);

function Members() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const navigate = Route.useNavigate();
  const q = useListSearch();
  const { role } = Route.useSearch();
  const { roles, byId } = useRoles();
  const list = useList(MemberService.method.listMemberships, { search: q, filter: roleFilter(role) }, rows);
  const adminCount = list.data?.pages[0]?.adminCount ?? 0;
  const [editing, setEditing] = useState<Membership | null>(null);
  const [removing, setRemoving] = useState<Membership | null>(null);
  const update = useMutation(MemberService.method.updateMembership);
  const revoke = useMutation(MemberService.method.revokeMembership);
  const canUpdate = org.can("organization:members:update");
  const canDelete = org.can("organization:members:delete");
  const lastAdmin = useCallback(
    (m: Membership) => adminCount <= 1 && m.roleIds.some((id) => isAdmin(byId.get(id))),
    [adminCount, byId],
  );
  const col = columnsOf<Membership>();
  const columns = useMemo(
    () => [
      col.display({
        id: "member",
        header: t("team.member"),
        cell: ({ row: { original: m } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <Avatar name={m.user?.name || m.user?.email || "?"} size={28} />
            <span className="flex min-w-0 flex-col">
              <span className="flex items-center gap-2 truncate font-medium text-fg">
                {m.user?.name || m.user?.email}
                {m.user?.id === org.user?.id && <Badge tone="info">{t("team.you")}</Badge>}
                {m.status === MembershipStatus.REVOKED && <Badge>{t("team.revoked")}</Badge>}
              </span>
              {m.user?.name && <span className="truncate text-caption text-fg-subtle">{m.user.email}</span>}
            </span>
          </span>
        ),
      }),
      col.display({
        id: "roles",
        header: t("team.roles"),
        cell: ({ row: { original: m } }) => <RoleBadges ids={m.roleIds} byId={byId} />,
      }),
      col.accessor((m) => dateOf(m.user?.lastSignInAt), {
        id: "lastSignIn",
        header: t("team.lastSignIn"),
        meta: { width: "10rem" },
        cell: (c) =>
          c.getValue() ? <DateTime value={c.getValue()} relative /> : <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((m) => dateOf(m.createdAt), {
        id: "createdAt",
        header: t("team.joined"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: m } }) =>
          m.status !== MembershipStatus.REVOKED && (
            <RowMenu
              items={[
                canUpdate && {
                  label: t("team.changeRoles"),
                  icon: "security",
                  disabled: lastAdmin(m) || roles.length === 0,
                  onClick: () => setEditing(m),
                },
                canDelete && {
                  label: t("team.remove"),
                  icon: "delete",
                  danger: true,
                  disabled: lastAdmin(m) || m.user?.id === org.user?.id,
                  onClick: () => setRemoving(m),
                },
              ]}
            />
          ),
      }),
    ],
    [col, t, byId, roles.length, org.user?.id, canUpdate, canDelete, lastAdmin],
  );
  return (
    <>
      <Toolbar
        className="pt-4"
        actions={
          roles.length > 0 && (
            <div className="w-48">
              <Select
                size="sm"
                aria-label={t("team.roles")}
                value={role ?? ""}
                onValueChange={(v) => void navigate({ search: (s) => ({ ...s, role: v || undefined }) })}
                options={[
                  { value: "", label: t("team.allRoles") },
                  ...roles.map((r) => ({ value: r.id, label: r.name })),
                ]}
              />
            </div>
          )
        }
      >
        <SearchField placeholder={t("team.searchEmail")} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("team.members")}
          columns={columns}
          getRowId={(m) => m.id}
          empty={
            <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
          }
          {...list.table}
        />
      )}
      {editing && (
        <RolesDialog
          title={t("team.changeRoles")}
          description={editing.user?.email}
          initial={editing.roleIds}
          onClose={() => setEditing(null)}
          onSave={async (roleIds) => {
            await update.mutateAsync({ membership: { id: editing.id, roleIds }, updateMask: { paths: ["role_ids"] } });
            await queryClient.invalidateQueries();
            toast(t("common.saved"), { type: "success" });
          }}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        danger
        title={t("team.removeTitle", { email: removing?.user?.email ?? "" })}
        description={t("team.removeHint")}
        confirmLabel={t("team.remove")}
        onConfirm={async () => {
          if (!removing) return;
          await revoke.mutateAsync({ membershipId: removing.id });
          await queryClient.invalidateQueries();
          toast(t("team.removed"), { type: "success" });
          setRemoving(null);
        }}
      />
    </>
  );
}
