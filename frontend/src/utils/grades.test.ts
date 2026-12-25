import { describe, expect, it } from "vitest";
import { computeWeightedAverage, formatAvg, groupHomeworks } from "./grades";

describe("grades math (Value100)", () => {
  it("computes exact weighted average", () => {
    const avg = computeWeightedAverage([
      { value_100: 500, weight: 2.0 },
      { value_100: 400, weight: 1.0 },
    ]);
    expect(avg).toBeCloseTo(4.6667, 3);
    expect(formatAvg(avg)).toBe("4.67");
  });

  it("handles empty list cleanly", () => {
    expect(computeWeightedAverage([])).toBe(0);
    expect(formatAvg(0)).toBe("—");
  });

  it("groups homeworks into overdue, soon, later, done", () => {
    const groups = groupHomeworks(
      [
        { due_date: "2026-12-20", done: false },
        { due_date: "2026-12-26", done: false },
        { due_date: "2026-12-30", done: false },
        { due_date: "2026-12-20", done: true },
      ],
      "2026-12-25",
      "2026-12-26",
    );
    expect(groups.overdue).toHaveLength(1);
    expect(groups.soon).toHaveLength(1);
    expect(groups.later).toHaveLength(1);
    expect(groups.done).toHaveLength(1);
  });
});
