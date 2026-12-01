// The console of an organization: the frame of every page under /o/$org,
// for a signed-in member of the organization.

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { createQueryOptions, TransportProvider } from "@connectrpc/connect-query";
import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";
import { AuthService, OrganizationAccessSchema } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { type AccountOrganization, AccountService } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { useMemo } from "react";
import { ConsoleShell } from "~/components/shell.tsx";
import { fetchCapabilities } from "~/lib/cloud.tsx";
import { isCode } from "~/lib/query.ts";
import { useSessionSync } from "~/lib/session-sync.ts";
import { createTransport } from "~/lib/transport.ts";

export const Route = createFileRoute("/o/$org")({
  beforeLoad: async ({ context, params, location }) => {
    const caps = await fetchCapabilities(context.queryClient);
    // In Tanvo Cloud identity holds no membership: the organization's cell
    // holds the member's access, and the control plane the list of their
    // organizations, across regions.
    const transport = createTransport(caps.cloud ? params.org : undefined);
    const fetchMe = () =>
      context.queryClient.fetchQuery({
        ...createQueryOptions(AuthService.method.getCurrentUser, {}, { transport }),
        staleTime: 60_000,
      });
    let me: Awaited<ReturnType<typeof fetchMe>>;
    let account: AccountOrganization[] | undefined;
    try {
      me = await fetchMe();
      if (caps.cloud) {
        const list = await context.queryClient.fetchQuery({
          ...createQueryOptions(AccountService.method.listOrganizations, {}, { transport: createTransport() }),
          staleTime: 60_000,
        });
        account = list.organizations;
      }
    } catch (err) {
      if (isCode(err, Code.Unauthenticated)) throw redirect({ to: "/sign-in", search: { redirect: location.href } });
      throw err;
    }
    // An organization the user is not a member of, or one that refuses the
    // session's sign-in (single sign-on bound to another provider), shows
    // the forbidden page rather than another organization.
    const access = me.organizations.find((o) => o.organizationId === params.org);
    if (!access) throw new ConnectError("organization not accessible", Code.PermissionDenied);
    const organizations = account
      ? account.map((o) => create(OrganizationAccessSchema, { organizationId: o.id, organizationName: o.name }))
      : me.organizations;
    const cloud = account?.find((o) => o.id === params.org);
    return { access, user: me.user, organizations, cloud, account };
  },
  component: OrgLayout,
});

function OrgLayout() {
  const { org } = Route.useParams();
  const { user } = Route.useRouteContext();
  useSessionSync(user?.id);
  const transport = useMemo(() => createTransport(org), [org]);
  return (
    <TransportProvider transport={transport}>
      <ConsoleShell>
        <Outlet />
      </ConsoleShell>
    </TransportProvider>
  );
}
