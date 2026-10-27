// The root: the first organization of a signed-in user, else sign-in.
import { Code } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { isCode } from "~/lib/query.ts";
import { createTransport } from "~/lib/transport.ts";

export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    let orgs: { organizationId: string }[];
    try {
      const me = await context.queryClient.fetchQuery(
        createQueryOptions(AuthService.method.getCurrentUser, {}, { transport: createTransport() }),
      );
      orgs = me.organizations;
    } catch (err) {
      if (isCode(err, Code.Unauthenticated)) throw redirect({ to: "/sign-in" });
      throw err;
    }
    if (orgs.length === 0) throw redirect({ to: "/sign-in" });
    throw redirect({ to: "/o/$org", params: { org: orgs[0].organizationId } });
  },
});
