// Class name helpers shared by the components.

/** Joins the truthy class names. */
export function cx(...names: (string | false | null | undefined)[]): string {
  return names.filter(Boolean).join(" ");
}

/** A className prop of Base UI: a string or a function of the component's state. */
export type ClassName<State> = string | ((state: State) => string | undefined) | undefined;

/** Prepends base to a className prop, keeping it a function when it is one. */
export function withBase<State>(base: string, className: ClassName<State>): string | ((state: State) => string) {
  if (typeof className === "function") return (state: State) => cx(base, className(state));
  return cx(base, className);
}
