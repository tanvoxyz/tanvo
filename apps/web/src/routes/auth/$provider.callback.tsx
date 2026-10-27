// The return of an OpenID Connect sign-in: completed on the server, which
// sets the session cookie, then on to the console.
import { createFileRoute, redirect } from "@tanstack/react-router";
import { createServerFn } from "@tanstack/react-start";
import { getRequest, setResponseHeader } from "@tanstack/react-start/server";
import { z } from "zod";
import { proxyCall } from "~/lib/server/call.ts";

const complete = createServerFn({ method: "POST" })
  .validator(z.object({ code: z.string(), state: z.string() }))
  .handler(async ({ data }) => {
    const res = await proxyCall(getRequest(), "tanvo.access.v1.AuthService/CompleteOidcSignIn", data);
    for (const c of res.cookies) setResponseHeader("set-cookie", c);
    if (!res.ok) return { ok: false as const };
    const orgs = (res.body as { organizations?: { organizationId?: string }[] }).organizations ?? [];
    return { ok: true as const, organization: orgs[0]?.organizationId };
  });

export const Route = createFileRoute("/auth/$provider/callback")({
  validateSearch: z.object({ code: z.string().optional(), state: z.string().optional(), error: z.string().optional() }),
  loaderDeps: ({ search }) => search,
  loader: async ({ deps }) => {
    if (!deps.code || !deps.state) throw redirect({ to: "/sign-in", search: { error: deps.error ?? "oidc" } });
    const res = await complete({ data: { code: deps.code, state: deps.state } });
    if (!res.ok) throw redirect({ to: "/sign-in", search: { error: "oidc" } });
    throw redirect(res.organization ? { to: "/o/$org", params: { org: res.organization } } : { to: "/" });
  },
});
