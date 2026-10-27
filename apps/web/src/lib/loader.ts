// Route loaders: queries fetched before a page renders, so that server
// rendering includes them and the page reads them from the cache.
import type { DescMessage, DescMethodUnary, MessageInitShape, MessageShape } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import type { QueryClient } from "@tanstack/react-query";
import { notFound } from "@tanstack/react-router";
import { isCode } from "./query.ts";
import { createTransport } from "./transport.ts";

/** Fetches a query of organization org into the cache; NotFound becomes the router's not-found. */
export async function ensure<I extends DescMessage, O extends DescMessage>(
  queryClient: QueryClient,
  org: string,
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
): Promise<MessageShape<O>> {
  try {
    return await queryClient.ensureQueryData(createQueryOptions(method, input, { transport: createTransport(org) }));
  } catch (err) {
    if (isCode(err, Code.NotFound) || isCode(err, Code.InvalidArgument)) throw notFound();
    throw err;
  }
}
