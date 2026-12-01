// The organization the console acts in, and the user's access to it.

import { getRouteApi } from "@tanstack/react-router";
import type { OrganizationAccess } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import type { User } from "@tanvo/proto/tanvo/access/v1/member_pb";
import type { AccountOrganization } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";

const orgRoute = getRouteApi("/o/$org");

/** The organization of the page, the user and their permissions in it. */
export function useOrg(): {
  id: string;
  access: OrganizationAccess;
  user: User | undefined;
  organizations: OrganizationAccess[];
  can: (permission: string) => boolean;
  /** The organization in Tanvo Cloud, with its region and state; undefined when self-hosted. */
  cloud: AccountOrganization | undefined;
  /** The region code of one of the member's organizations in Tanvo Cloud. */
  regionOf: (organizationId: string) => string | undefined;
} {
  const { access, user, organizations, cloud, account } = orgRoute.useRouteContext();
  return {
    id: access.organizationId,
    access,
    user,
    organizations,
    can: (permission) => access.permissions.includes(permission),
    cloud,
    regionOf: (id) => account?.find((o) => o.id === id)?.region?.code,
  };
}
