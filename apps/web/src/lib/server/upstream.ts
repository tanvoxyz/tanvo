// Calls from the console server to the API and analytics servers.

/**
 * fetch, with a failure to reach the server answered as a Connect
 * "unavailable" error (HTTP 503), so that callers and the browser see a
 * Connect error rather than an unhandled exception.
 */
export async function fetchUpstream(input: string | URL | Request, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(input, init);
  } catch (err) {
    if (init?.signal?.aborted) throw err;
    return Response.json(
      { code: "unavailable", message: "the API server is unreachable" },
      { status: 503, headers: { "cache-control": "no-store" } },
    );
  }
}
