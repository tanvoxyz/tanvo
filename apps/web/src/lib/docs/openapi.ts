// The API reference of the documentation, generated from the OpenAPI
// document of libs/proto (the REST transcoding of the Connect API). The
// document is bundled as text, so that the reference renders where no
// file system is (Cloudflare Workers).
import { createOpenAPI } from "fumadocs-openapi/server";
import { parse } from "yaml";
import spec from "../../../../../libs/proto/gen/openapi/tanvo.openapi.yaml?raw";

type Operation = { summary?: string; tags?: string[] };
type Doc = Record<string, unknown> & {
  info: Record<string, unknown>;
  components: Record<string, unknown>;
  paths: Record<string, Record<string, Operation>>;
};

/** Services of the internal contracts, which the reference leaves out. */
const internalServices = new Set(["CellAdminService", "DirectoryService", "ClaimsService", "AccountService"]);

/**
 * The OpenAPI document, with the title, servers and security the generator
 * leaves out, and without the internal services' operations.
 */
function document() {
  const doc = parse(spec) as Doc;
  for (const [path, item] of Object.entries(doc.paths)) {
    for (const [method, op] of Object.entries(item)) {
      if (op.tags?.some((t) => internalServices.has(t))) delete item[method];
    }
    if (Object.keys(item).length === 0) delete doc.paths[path];
  }
  if (Array.isArray(doc.tags)) {
    doc.tags = doc.tags.filter((t: { name?: string }) => !internalServices.has(t.name ?? ""));
  }
  doc.info = {
    ...doc.info,
    title: "Tanvo API",
    description:
      "The REST API of Tanvo. Every request carries `Authorization: Bearer <API key>`; the key acts in its organization.",
  };
  doc.servers = [{ url: "http://localhost:8080", description: "A local server" }];
  doc.components = {
    ...doc.components,
    securitySchemes: { apiKey: { type: "http", scheme: "bearer", description: "An API key of the organization." } },
  };
  doc.security = [{ apiKey: [] }];
  return doc;
}

const doc = document();

export const openapi = createOpenAPI({
  input: { tanvo: () => doc as never },
});

const kebab = (s: string) => s.replace(/([a-z0-9])([A-Z])/g, "$1-$2").toLowerCase();

function operation(item: { path?: string; method: string }): Operation {
  return item.path ? (doc.paths[item.path]?.[item.method] ?? {}) : {};
}

/** The folder of an operation's page: its service, as customer for CustomerService. */
export function serviceSlug(item: { path?: string; method: string }): string {
  return kebab((operation(item).tags?.[0] ?? "other").replace(/Service$/, ""));
}

/** The file of an operation's page: its method, as list-customers for ListCustomers. */
export function operationSlug(item: { path?: string; method: string }): string {
  return kebab(operation(item).summary ?? `${item.method}-${item.path ?? ""}`);
}
