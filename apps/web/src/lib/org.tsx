// The organization the console acts in, and the user's access to it.

import { getRouteApi } from "@tanstack/react-router";
import type { OrganizationAccess } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import type { User } from "@tanvo/proto/tanvo/access/v1/member_pb";

const orgRoute = getRouteApi("/o/$org");

/** The organization of the page, the user and their permissions in it. */
export function useOrg(): {
  id: string;
  access: OrganizationAccess;
  user: User | undefined;
  organizations: OrganizationAccess[];
  can: (permission: string) => boolean;
} {
  const { access, user, organizations } = orgRoute.useRouteContext();
  return {
    id: access.organizationId,
    access,
    user,
    organizations,
    can: (permission) => access.permissions.includes(permission),
  };
}
