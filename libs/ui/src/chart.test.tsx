import { beforeAll, describe, expect, test, vi } from "vitest";
import { Chart, chartColor, niceTicks } from "./chart.tsx";
import { renderUI } from "./test-utils.tsx";

describe("niceTicks", () => {
  const tests = [
    { name: "empty", min: 0, max: 0, want: [0, 1] },
    { name: "small", min: 0, max: 7, want: [0, 2, 4, 6, 8] },
    { name: "thousands", min: 0, max: 12600, want: [0, 5000, 10000, 15000] },
    { name: "fractions", min: 0, max: 0.9, want: [0, 0.25, 0.5, 0.75, 1] },
    { name: "negative", min: -30, max: 50, want: [-40, -20, 0, 20, 40, 60] },
    { name: "all negative includes zero", min: -80, max: -10, want: [-80, -60, -40, -20, 0] },
  ];
  for (const tt of tests)
    test(tt.name, () => {
      const got = niceTicks(tt.min, tt.max);
      expect(got, `got = ${got}, want = ${tt.want}`).toEqual(tt.want);
    });
});

test("chartColor cycles six slots", () => {
  expect(chartColor(0)).toBe("var(--tanvo-color-chart-1)");
  expect(chartColor(6)).toBe("var(--tanvo-color-chart-1)");
});

beforeAll(() => {
  // jsdom lays nothing out: the chart sees a width of 400.
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private cb: ResizeObserverCallback) {}
      observe() {
        this.cb([{ contentRect: { width: 400 } } as ResizeObserverEntry], this as never);
      }
      disconnect() {}
    },
  );
});

test("Chart carries its data in a table", () => {
  const { getByRole } = renderUI(
    <Chart
      label="Revenue"
      data={[
        { label: "Jan", title: "January 2026", values: { a: 10, b: 2 } },
        { label: "Feb", title: "February 2026", values: { a: 12 } },
      ]}
      series={[
        { key: "a", label: "Paid" },
        { key: "b", label: "Failed" },
      ]}
      format={(v) => `$${v}`}
    />,
  );
  const table = getByRole("table", { hidden: true });
  expect(table.textContent).toContain("January 2026$10$2");
  expect(table.textContent).toContain("February 2026$12—");
});
