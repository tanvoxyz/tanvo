// Helpers of the customer pages.
import type { Customer } from "@tanvo/proto/tanvo/customer/v1/customer_pb";

/** The name a customer is shown by. */
export function customerName(c: Pick<Customer, "name" | "firstname" | "lastname" | "externalId">): string {
  return c.name || [c.firstname, c.lastname].filter(Boolean).join(" ") || c.externalId;
}
