// The console server's configuration, from the environment: process.env on
// Node, the Worker's vars and secrets on Cloudflare (nodejs_compat
// populates process.env).

/** The origin of the API server the console calls. */
export function apiUrl(): string {
  return (process.env.TANVO_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");
}

/** The origin of the analytics service serving the Data API; the API server's by default, as behind the ingress. */
export function analyticsUrl(): string {
  return (process.env.TANVO_ANALYTICS_URL ?? apiUrl()).replace(/\/+$/, "");
}

/** The origin of the assistant service; the API server's by default, as behind the ingress. */
export function assistantUrl(): string {
  return (process.env.TANVO_ASSISTANT_URL ?? apiUrl()).replace(/\/+$/, "");
}

/** Whether cookies are marked Secure: on unless the console is served over plain HTTP locally. */
export function secureCookies(request: Request): boolean {
  if (process.env.TANVO_WEB_INSECURE_COOKIES === "1") return false;
  return new URL(request.url).protocol === "https:";
}
