// The console of an organization: the frame of every page under /o/$org,
// for a signed-in member of the organization.
import { Code } from "@connectrpc/connect";
import { createQueryOptions, TransportProvider } from "@connectrpc/connect-query";
import { createFileRoute, notFound, Outlet, redirect } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { useMemo } from "react";
import { ConsoleShell } from "~/components/shell.tsx";
import { isCode } from "~/lib/query.ts";
import { useSessionSync } from "~/lib/session-sync.ts";
import { createTransport } from "~/lib/transport.ts";

export const Route = createFileRoute("/o/$org")({
  beforeLoad: async ({ context, params, location }) => {
    let me: Awaited<ReturnType<typeof fetchMe>>;
    const fetchMe = () =>
      context.queryClient.fetchQuery({
        ...createQueryOptions(AuthService.method.getCurrentUser, {}, { transport: createTransport() }),
        staleTime: 60_000,
      });
    try {
      me = await fetchMe();
    } catch (err) {
      if (isCode(err, Code.Unauthenticated)) throw redirect({ to: "/sign-in", search: { redirect: location.href } });
      throw err;
    }
    const access = me.organizations.find((o) => o.organizationId === params.org);
    if (!access) {
      if (me.organizations.length > 0)
        throw redirect({ to: "/o/$org", params: { org: me.organizations[0].organizationId } });
      throw notFound();
    }
    return { access, user: me.user, organizations: me.organizations };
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
