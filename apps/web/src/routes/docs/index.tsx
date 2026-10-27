// /docs: the documentation in the visitor's language.
import { createFileRoute, redirect } from "@tanstack/react-router";
import { readPrefs } from "~/lib/prefs.ts";

export const Route = createFileRoute("/docs/")({
  beforeLoad: () => {
    throw redirect({ to: "/docs/$lang/$", params: { lang: readPrefs().locale, _splat: "" } });
  },
});
