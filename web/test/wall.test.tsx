import { describe, expect, it } from "vitest";
import type { GarageCar } from "../src/api";
import { countLine, formatLearnedDate } from "../src/garage/wall";

const car = (id: number, learned_at: string): GarageCar => ({
  id,
  name: `Car ${id}`,
  brand: "B",
  year_introduced: 2000,
  photo_url: "/photos/x.png",
  learned_at,
  extra: false,
});

describe("wall", () => {
  it("formats dates in Pacific time", () => {
    expect(formatLearnedDate("2026-12-21T18:00:00Z")).toBe("December 21, 2026");
    expect(formatLearnedDate("2026-12-22T03:00:00Z")).toBe("December 21, 2026");
  });

  it("counts with the earliest learned date", () => {
    const cars = [
      car(2, "2026-12-24T19:00:00Z"),
      car(1, "2026-12-21T18:00:00Z"),
    ];
    expect(countLine(5, cars)).toBe("2 of 5 cars · since December 21, 2026");
  });

  it("omits since when nothing is learned", () => {
    expect(countLine(5, [])).toBe("0 of 5 cars");
  });
});
