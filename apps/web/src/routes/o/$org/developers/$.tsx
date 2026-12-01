// The developers area opens in the panel at the bottom of the console
// (lib/devtools.tsx): its addresses open the organization's home with the
// panel at the same place.
import { createFileRoute, redirect } from "@tanstack/react-router";
import { devtoolsParam } from "~/lib/devtools.tsx";

export const Route = createFileRoute("/o/$org/developers/$")({
  beforeLoad: ({ params, location }) => {
    const search = new URLSearchParams(location.searchStr);
    search.delete(devtoolsParam);
    const rest = search.toString();
    throw redirect({
      to: "/o/$org",
      params: { org: params.org },
      search: { [devtoolsParam]: `/${params._splat ?? ""}${rest ? `?${rest}` : ""}` } as never,
      replace: true,
    });
  },
});
