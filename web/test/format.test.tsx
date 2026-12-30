import { afterEach, describe, expect, it, vi } from "vitest";
import { getToday, markLearned, type Car } from "../src/api";
import * as copy from "../src/copy";
import { creditLine, eyebrowText, formatPrice } from "../src/format";

const base: Car = {
  id: 1,
  name: "Miata",
  brand: "Mazda",
  year_introduced: 1989,
  photo_url: "/photos/x.jpg",
  summary: "s",
  kind: "Roadster",
  in_production: true,
  new_price_usd: 30000,
  photo_credit: "Ann",
  photo_source: "Wikimedia",
  photo_license: "CC BY",
};

afterEach(() => vi.unstubAllGlobals());

describe("copy", () => {
  it("has the ADR-11 strings", () => {
    expect(copy.LOADING).toBe("Loading today's car…");
    expect(copy.LEARNED_TITLE).toBe("Parked in your garage.");
    expect(copy.GOT_IT_ERROR).toBe("Couldn't park this car. Try Got it again.");
    expect(copy.EMPTY_CATALOG).toBe("No car is waiting.");
  });
});

describe("formatPrice", () => {
  it("formats dollars", () => {
    expect(formatPrice(base)).toBe("$30,000");
  });
  it("says no longer sold", () => {
    expect(formatPrice({ ...base, in_production: false })).toBe(
      "No longer sold",
    );
  });
  it("handles a missing price", () => {
    expect(formatPrice({ ...base, new_price_usd: null })).toBe(
      "Price not recorded",
    );
  });
});

describe("creditLine", () => {
  it("joins all parts", () => {
    expect(creditLine(base)).toBe("Photo: Ann · Wikimedia, CC BY");
  });
  it("omits the license", () => {
    expect(creditLine({ ...base, photo_license: null })).toBe(
      "Photo: Ann · Wikimedia",
    );
  });
  it("omits the source", () => {
    expect(creditLine({ ...base, photo_source: null })).toBe(
      "Photo: Ann, CC BY",
    );
  });
  it("uses the source alone", () => {
    expect(creditLine({ ...base, photo_credit: null })).toBe(
      "Photo: Wikimedia, CC BY",
    );
  });
  it("is null with no credit or source", () => {
    expect(
      creditLine({ ...base, photo_credit: null, photo_source: null }),
    ).toBeNull();
  });
});

describe("eyebrowText", () => {
  it("uses Los Angeles time", () => {
    expect(eyebrowText(new Date("2026-12-31T03:00:00Z"))).toBe(
      "Wednesday, December 30 · Car of the day",
    );
  });
});

describe("api normalising", () => {
  const bare = { id: 2, name: "A", brand: "B", year_introduced: 2000 };
  it("fills missing car fields on getToday", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: true,
        status: 200,
        json: async () => ({ state: "waiting", car: bare }),
      })),
    );
    const t = await getToday();
    expect(t.car).toMatchObject({
      summary: "",
      kind: "",
      in_production: true,
      new_price_usd: null,
      photo_credit: null,
      photo_source: null,
      photo_license: null,
    });
  });
  it("normalises markLearned and passes through empty", async () => {
    const f = vi
      .fn()
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
        json: async () => ({ state: "learned", car: bare }),
      })
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
        json: async () => ({ state: "empty", car: null }),
      });
    vi.stubGlobal("fetch", f);
    expect((await markLearned(2)).car?.in_production).toBe(true);
    expect(await getToday()).toEqual({ state: "empty", car: null });
  });
});
