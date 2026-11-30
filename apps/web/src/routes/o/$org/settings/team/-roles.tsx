// The roles of the team pages: the organization's roles, their badges, and a
// dialog choosing the roles of a member or an invite.
import { useQuery } from "@connectrpc/connect-query";
import { MemberService, type Role } from "@tanvo/proto/tanvo/access/v1/member_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Checkbox } from "@tanvo/ui/checkbox";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { useOrg } from "~/lib/org.tsx";

/** The organization's roles, and a lookup by ID; empty without roles:read. */
export function useRoles(): { roles: Role[]; byId: Map<string, Role>; loading: boolean } {
  const org = useOrg();
  const q = useQuery(MemberService.method.listRoles, { pageSize: 1000 }, { enabled: org.can("roles:read") });
  const roles = q.data?.roles ?? [];
  return { roles, byId: new Map(roles.map((r) => [r.id, r])), loading: q.isPending && org.can("roles:read") };
}

/** The admin role: the built-in role holding every permission. */
export function isAdmin(role: Role | undefined): boolean {
  return !!role?.builtIn && role.code === "admin";
}

/** Badges of roles by ID. */
export function RoleBadges({ ids, byId }: { ids: readonly string[]; byId: Map<string, Role> }) {
  return (
    <span className="flex flex-wrap gap-1">
      {ids.map((id) => {
        const r = byId.get(id);
        return (
          <Badge key={id} tone={isAdmin(r) ? "violet" : "neutral"}>
            {r?.name ?? id.slice(0, 8)}
          </Badge>
        );
      })}
    </span>
  );
}

/** A list of role checkboxes. */
export function RolePicker({
  roles,
  value,
  onChange,
}: {
  roles: Role[];
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      {roles.map((r) => {
        // A role the member cannot grant may be kept or removed, not added.
        const locked = !r.grantable && !value.includes(r.id);
        return (
          <Checkbox
            key={r.id}
            label={r.name}
            description={
              locked
                ? t("team.roleNotGrantable")
                : r.description || t("team.permissionCount", { count: r.permissions.length })
            }
            checked={value.includes(r.id)}
            disabled={locked}
            onCheckedChange={(on) => onChange(on ? [...value, r.id] : value.filter((x) => x !== r.id))}
          />
        );
      })}
    </div>
  );
}

/** A dialog changing the roles of a member or an invite. */
export function RolesDialog({
  title,
  description,
  initial,
  onSave,
  onClose,
}: {
  title: string;
  description?: string;
  initial: string[];
  onSave: (ids: string[]) => Promise<void>;
  onClose: () => void;
}) {
  const t = useT();
  const { roles } = useRoles();
  const [value, setValue] = useState(initial);
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      description={description}
      size="sm"
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={busy}
            disabled={value.length === 0}
            onClick={async () => {
              setBusy(true);
              try {
                await onSave(value);
                onClose();
              } finally {
                setBusy(false);
              }
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <RolePicker roles={roles} value={value} onChange={setValue} />
    </Dialog>
  );
}
