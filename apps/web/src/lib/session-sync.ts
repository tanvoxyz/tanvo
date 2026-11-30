// Keeps the console's browser tabs on one session: signing out in one tab
// signs the others out, and a sign-in as another user reloads them. The
// session cookie is httpOnly, so the broadcast is only a signal: each tab
// asks the server who it is.
import { Code } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { useEffect } from "react";
import { isCode } from "~/lib/query.ts";
import { createTransport } from "~/lib/transport.ts";

const channelName = "tanvo.session";

/** A change of session announced to the other tabs. */
export type SessionEvent = "signed-in" | "signed-out";

/** Tells the other tabs of the browser that the session changed. */
export function announceSession(event: SessionEvent): void {
  if (typeof BroadcastChannel === "undefined") return;
  const channel = new BroadcastChannel(channelName);
  channel.postMessage(event);
  channel.close();
}

/** Leaves the console for path, dropping every cached answer. */
function leave(queryClient: QueryClient, path: string) {
  queryClient.clear();
  location.assign(path);
}

/**
 * Follows the session of the other tabs while a console page is open for
 * userId: a sign-out elsewhere leads to the sign-in page, and a sign-in as
 * another user reloads the console. The session is checked again when the
 * tab becomes visible or is restored from the back-forward cache.
 */
export function useSessionSync(userId: string | undefined): void {
  const queryClient = useQueryClient();
  useEffect(() => {
    const check = async () => {
      try {
        const me = await queryClient.fetchQuery({
          ...createQueryOptions(AuthService.method.getCurrentUser, {}, { transport: createTransport() }),
          staleTime: 0,
        });
        if (me.user?.id !== userId) leave(queryClient, "/");
      } catch (err) {
        if (isCode(err, Code.Unauthenticated)) leave(queryClient, "/sign-in");
      }
    };
    const onMessage = (e: MessageEvent<SessionEvent>) => {
      if (e.data === "signed-out") leave(queryClient, "/sign-in");
      else if (e.data === "signed-in") void check();
    };
    const onVisible = () => {
      if (document.visibilityState === "visible") void check();
    };
    const onPageShow = (e: PageTransitionEvent) => {
      if (e.persisted) void check();
    };
    const channel = typeof BroadcastChannel === "undefined" ? undefined : new BroadcastChannel(channelName);
    channel?.addEventListener("message", onMessage);
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("pageshow", onPageShow);
    return () => {
      channel?.close();
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("pageshow", onPageShow);
    };
  }, [queryClient, userId]);
}
