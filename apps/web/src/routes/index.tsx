// The root: the first organization of a signed-in user, else sign-in; in
// Tanvo Cloud, a member without an organization creates one.
import { Code } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { AccountService } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { fetchCapabilities } from "~/lib/cloud.tsx";
import { isCode } from "~/lib/query.ts";
import { createTransport } from "~/lib/transport.ts";

export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    let orgs: string[];
    let cloud = false;
    try {
      cloud = (await fetchCapabilities(context.queryClient)).cloud;
      if (cloud) {
        const list = await context.queryClient.fetchQuery(
          createQueryOptions(AccountService.method.listOrganizations, {}, { transport: createTransport() }),
        );
        orgs = list.organizations.map((o) => o.id);
      } else {
        const me = await context.queryClient.fetchQuery(
          createQueryOptions(AuthService.method.getCurrentUser, {}, { transport: createTransport() }),
        );
        orgs = me.organizations.map((o) => o.organizationId);
      }
    } catch (err) {
      if (isCode(err, Code.Unauthenticated)) throw redirect({ to: "/sign-in" });
      throw err;
    }
    if (orgs.length === 0) throw redirect({ to: cloud ? "/organizations/new" : "/sign-in" });
    throw redirect({ to: "/o/$org", params: { org: orgs[0] } });
  },
});
