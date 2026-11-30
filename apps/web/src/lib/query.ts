// The query client of the console and its handling of errors.
import { Code, ConnectError } from "@connectrpc/connect";
import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { toast } from "@tanvo/ui/toast";

/** Whether err is a Connect error of code. */
export function isCode(err: unknown, code: Code): boolean {
  return err instanceof ConnectError && err.code === code;
}

/** The message of an error, for a toast or a callout. */
export function errorMessage(err: unknown): string {
  if (err instanceof ConnectError) return err.rawMessage;
  if (err instanceof Error) return err.message;
  return String(err);
}

// The customer portal has no sign-in: its pages show the expired link instead.
function onUnauthenticated(err: unknown) {
  if (
    typeof window !== "undefined" &&
    isCode(err, Code.Unauthenticated) &&
    !location.pathname.startsWith("/sign-in") &&
    !location.pathname.startsWith("/invitation/") &&
    !location.pathname.startsWith("/customer-portal/")
  ) {
    location.assign(`/sign-in?redirect=${encodeURIComponent(location.pathname + location.search)}`);
  }
}

/** A query client, one per request on the server and one in the browser. */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: (count, err) =>
          count < 2 &&
          !(
            err instanceof ConnectError &&
            [Code.Unauthenticated, Code.PermissionDenied, Code.NotFound, Code.InvalidArgument].includes(err.code)
          ),
      },
    },
    queryCache: new QueryCache({ onError: onUnauthenticated }),
    mutationCache: new MutationCache({
      onError: (err, _vars, _ctx, mutation) => {
        onUnauthenticated(err);
        // Forms show their own errors; other mutations get a toast.
        if (!mutation.meta?.silent) toast(errorMessage(err), { type: "error" });
      },
    }),
  });
}

declare module "@tanstack/react-query" {
  interface Register {
    mutationMeta: { silent?: boolean };
  }
}
