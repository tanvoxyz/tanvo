// Tanvo Cloud in the console (cloud §12): the capabilities the console
// discovers at run time, which a self-hosted installation has none of,
// and the nearest region.
import type { QueryClient } from "@tanstack/react-query";
import { useSuspenseQuery } from "@tanstack/react-query";
import { createServerFn } from "@tanstack/react-start";
import { getRequest, setResponseHeader } from "@tanstack/react-start/server";
import { useEffect, useState } from "react";
import { resolveAccess } from "./server/access.ts";
import { type Capabilities, capabilities, type Region } from "./server/cloud.ts";

export type { Capabilities, Region };

/** Reads the deployment's capabilities on the console server. */
export const getCapabilities = createServerFn({ method: "GET" }).handler(async (): Promise<Capabilities> => {
  const access = await resolveAccess(getRequest());
  for (const c of access.cookies) setResponseHeader("set-cookie", c);
  return capabilities(access.token);
});

// The Cloud's capabilities read before sign-in carry no region yet, and
// are read again at the next use.
const capabilitiesQuery = {
  queryKey: ["capabilities"],
  queryFn: () => getCapabilities(),
  staleTime: (q: { state: { data?: Capabilities } }) =>
    q.state.data?.cloud && q.state.data.regions.length === 0 ? 0 : 5 * 60_000,
} as const;

/** The capabilities, for a route's loader. */
export function fetchCapabilities(queryClient: QueryClient): Promise<Capabilities> {
  return queryClient.fetchQuery(capabilitiesQuery);
}

/** The capabilities, for a component under a route that fetched them. */
export function useCapabilities(): Capabilities {
  return useSuspenseQuery(capabilitiesQuery).data;
}

/** The label of a region: its city and code. */
export function regionLabel(r: { city?: string; code?: string }): string {
  return r.city ? `${r.city} (${r.code})` : (r.code ?? "");
}

/** How many times each endpoint is timed; the fastest counts. */
const probes = 2;

/** Times a round trip to an endpoint's health check, Infinity when it fails. */
async function timeOf(endpoint: string): Promise<number> {
  let best = Number.POSITIVE_INFINITY;
  for (let i = 0; i < probes; i++) {
    const start = performance.now();
    try {
      // An opaque response is enough to time the round trip.
      await fetch(`${endpoint.replace(/\/+$/, "")}/healthz`, { mode: "no-cors", cache: "no-store" });
      best = Math.min(best, performance.now() - start);
    } catch {
      return best;
    }
  }
  return best;
}

/**
 * The code of the region nearest the browser, by the round trip to each
 * region's endpoint; the home region until they are timed, or when none
 * answers.
 */
export function useNearestRegion(regions: Region[]): string | undefined {
  const home = regions.find((r) => r.home)?.code ?? regions[0]?.code;
  const [nearest, setNearest] = useState<string | undefined>(undefined);
  const key = regions.map((r) => r.endpoint).join(" ");
  // biome-ignore lint/correctness/useExhaustiveDependencies: the endpoints are the dependency, by value.
  useEffect(() => {
    if (regions.length < 2) return;
    let live = true;
    void Promise.all(regions.map((r) => timeOf(r.endpoint))).then((times) => {
      if (!live) return;
      const i = times.indexOf(Math.min(...times));
      if (Number.isFinite(times[i])) setNearest(regions[i].code);
    });
    return () => {
      live = false;
    };
  }, [key]);
  return nearest ?? home;
}
