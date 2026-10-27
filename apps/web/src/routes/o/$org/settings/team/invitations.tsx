import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { type Invite, type ListInvitesResponse, MemberService } from "@tanvo/proto/tanvo/access/v1/member_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { RowMenu } from "../-layout.tsx";
import { RoleBadges, RolesDialog, useRoles } from "./-roles.tsx";

export const Route = createFileRoute("/o/$org/settings/team/invitations")({
  validateSearch: listSearch,
  component: Invitations,
});

const rows = (r: ListInvitesResponse) => r.invites;

function Invitations() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const q = useListSearch();
  const { roles, byId } = useRoles();
  const list = useList(MemberService.method.listInvites, { search: q }, rows);
  const [editing, setEditing] = useState<Invite | null>(null);
  const [revoking, setRevoking] = useState<Invite | null>(null);
  const update = useMutation(MemberService.method.updateInvite);
  const revoke = useMutation(MemberService.method.revokeInvite);
  const canUpdate = org.can("organization:members:update");
  const canDelete = org.can("organization:members:delete");
  const col = columnsOf<Invite>();
  const columns = useMemo(
    () => [
      col.accessor("email", {
        header: t("common.email"),
        meta: { truncate: true },
        cell: (c) => <span className="font-medium text-fg">{c.getValue()}</span>,
      }),
      col.display({
        id: "roles",
        header: t("team.roles"),
        cell: ({ row: { original: i } }) => <RoleBadges ids={i.roleIds} byId={byId} />,
      }),
      col.accessor((i) => dateOf(i.expiresAt), {
        id: "expiresAt",
        header: t("team.expires"),
        meta: { width: "10rem" },
        cell: (c) => {
          const d = c.getValue();
          return d && d.getTime() < Date.now() ? (
            <Badge tone="warning">{t("team.expired")}</Badge>
          ) : (
            <DateTime value={d} relative />
          );
        },
      }),
      col.accessor((i) => dateOf(i.createdAt), {
        id: "createdAt",
        header: t("team.invitedOn"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: i } }) => (
          <RowMenu
            items={[
              canUpdate && {
                label: t("team.changeRoles"),
                icon: "security",
                disabled: roles.length === 0,
                onClick: () => setEditing(i),
              },
              canDelete && {
                label: t("team.revokeInvite"),
                icon: "close",
                danger: true,
                onClick: () => setRevoking(i),
              },
            ]}
          />
        ),
      }),
    ],
    [col, t, byId, roles.length, canUpdate, canDelete],
  );
  return (
    <>
      <Toolbar className="pt-4">
        <SearchField placeholder={t("team.searchEmail")} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("team.invitations")}
          columns={columns}
          getRowId={(i) => i.id}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState icon="mail" title={t("team.noInvites")} description={t("team.noInvitesHint")} />
            )
          }
          {...list.table}
        />
      )}
      {editing && (
        <RolesDialog
          title={t("team.changeRoles")}
          description={editing.email}
          initial={editing.roleIds}
          onClose={() => setEditing(null)}
          onSave={async (roleIds) => {
            await update.mutateAsync({ invite: { id: editing.id, roleIds }, updateMask: { paths: ["role_ids"] } });
            await queryClient.invalidateQueries();
            toast(t("common.saved"), { type: "success" });
          }}
        />
      )}
      <Confirm
        open={!!revoking}
        onOpenChange={(o) => !o && setRevoking(null)}
        danger
        title={t("team.revokeTitle", { email: revoking?.email ?? "" })}
        description={t("team.revokeHint")}
        confirmLabel={t("team.revokeInvite")}
        onConfirm={async () => {
          if (!revoking) return;
          await revoke.mutateAsync({ inviteId: revoking.id });
          await queryClient.invalidateQueries();
          toast(t("team.inviteRevoked"), { type: "success" });
          setRevoking(null);
        }}
      />
    </>
  );
}
