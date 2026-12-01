// The console server's route to the billing assistant, served by the
// assistant service rather than the core: the proxy exchanges the member's
// session for a short-lived MCP token (ServiceTokenService.CreateMcpToken),
// read-only unless the page asks for writes, and adds a Data API token
// when the member may read the Data API. The browser holds neither.
import { ServiceTokenService } from "@tanvo/proto/tanvo/access/v1/service_token_pb";
import { AssistantService } from "@tanvo/proto/tanvo/assistant/v1/assistant_pb";
import { serviceBase } from "./cloud.ts";
import { caller, dataApiToken, mint, TokenCache } from "./dataapi.ts";
import { proxyConnect } from "./proxy.ts";

/** Whether procedure is a method of the assistant. */
export function isAssistant(procedure: string): boolean {
  return procedure.startsWith(`${AssistantService.typeName}/`);
}

/** The request header with which the page asks for a token that writes ("1"). */
export const writesHeader = "x-tanvo-assistant-writes";

/** The header carrying the Data API token to the assistant. */
const dataApiHeader = "x-tanvo-data-api-token";

/** The validity of an MCP token minted for the assistant. */
const ttl = "3600s";

/**
 * The caches of the assistant's tokens. MCP tokens are reused until 20
 * minutes before they expire, so that an answer (15 minutes at most)
 * never outlives its token.
 */
export function assistantCaches(dataApi: TokenCache) {
  return { mcp: new TokenCache(20 * 60_000), dataApi };
}

const mcpProcedure = `${ServiceTokenService.typeName}/${ServiceTokenService.method.createMcpToken.name}`;

/** Forwards an assistant call with an MCP token, and a Data API token when the core grants one. */
export async function proxyAssistant(
  request: Request,
  procedure: string,
  caches: ReturnType<typeof assistantCaches>,
): Promise<Response> {
  const c = await caller(request);
  if (c instanceof Response) return c;
  const writes = request.headers.get(writesHeader) === "1";
  const key = `${c.key}:${c.org}:${writes ? "w" : "r"}`;
  let token = caches.mcp.get(key);
  if (!token) {
    const minted = await mint(request, c.session, c.org, mcpProcedure, JSON.stringify({ allowWrites: writes, ttl }));
    if (minted instanceof Response) return minted;
    caches.mcp.set(key, minted.token, minted.expires);
    token = minted.token;
  }
  const headers: Record<string, string> = {};
  // Without the Data API (no permission, no license, not configured) the
  // assistant answers from the core alone.
  const data = await dataApiToken(request, c, caches.dataApi);
  if (typeof data === "string") headers[dataApiHeader] = data;
  const base = await serviceBase(process.env.TANVO_ASSISTANT_URL, c.session, c.org);
  return proxyConnect(request, procedure, { credential: token, base, headers, cookies: c.cookies });
}
