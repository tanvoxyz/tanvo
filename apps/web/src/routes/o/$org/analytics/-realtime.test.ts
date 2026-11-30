import { describe, expect, it } from "vitest";
import { dimensionLabel, OTHER_KEY, realtimeSearch, windowOf } from "./-realtime.ts";

const now = Date.parse("2026-08-24T12:00:30.500Z");
const iso = (w: { from: Date; to: Date }) => [w.from.toISOString(), w.to.toISOString()];

describe("windowOf", () => {
  it.each([
    [{}, ["2026-08-23T12:00:30.000Z", "2026-08-24T12:00:30.000Z"]],
    [{ window: "6h" as const }, ["2026-08-24T06:00:30.000Z", "2026-08-24T12:00:30.000Z"]],
    [
      { window: "custom" as const, start: "2026-08-20T00:00:00.000Z", end: "2026-08-21T00:00:00.000Z" },
      ["2026-08-20T00:00:00.000Z", "2026-08-21T00:00:00.000Z"],
    ],
    // A custom window without bounds reads the last 24 hours.
    [{ window: "custom" as const }, ["2026-08-23T12:00:30.000Z", "2026-08-24T12:00:30.000Z"]],
  ])("%o", (s, want) => {
    expect(iso(windowOf(s, now))).toEqual(want);
  });
});

describe("realtimeSearch", () => {
  it("keeps the known values", () => {
    expect(realtimeSearch({ window: "12h", refresh: "5", dims: ["a", 3, "b"], start: "2026-08-20T00:00:00Z" })).toEqual(
      { window: "12h", refresh: 5, dims: ["a", "b"], start: "2026-08-20T00:00:00.000Z", end: undefined },
    );
  });

  it("drops the unknown ones", () => {
    expect(realtimeSearch({ window: "2h", refresh: 3, dims: [], start: "nope" })).toEqual({
      window: undefined,
      refresh: undefined,
      dims: undefined,
      start: undefined,
      end: undefined,
    });
  });
});

describe("dimensionLabel", () => {
  const labels = { other: "Other", default: "No dimension" };
  it.each([
    [{ key: "k", name: "eu", other: false }, "eu"],
    [{ key: "\u001f", name: "", other: false }, "No dimension"],
    [{ key: OTHER_KEY, name: "", other: true }, "Other"],
  ])("%o", (d, want) => {
    expect(dimensionLabel(d, labels)).toBe(want);
  });
});
