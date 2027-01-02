// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function extrastrictCar(id: number, extra: unknown) {
  return {
    id,
    name: `Car ${id}`,
    brand: "Buick",
    year_introduced: 1963,
    photo_url: `/photos/c${id}.jpg`,
    learned_at: "2026-12-22T17:00:00Z",
    extra,
  };
}

test("extrastrict", async () => {
  const cars = [
    extrastrictCar(1, "yes"),
    extrastrictCar(2, "false"),
    extrastrictCar(3, 1),
    extrastrictCar(4, "true"),
    extrastrictCar(5, true),
  ];
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ total_cars: 200, cars }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  render(<GaragePage />);
  const items = await screen.findAllByRole("listitem");
  expect(items).toHaveLength(5);
  for (const i of [0, 1, 2, 3]) {
    expect(within(items[i] as HTMLElement).queryByText("Extra")).toBeNull();
  }
  expect(within(items[4] as HTMLElement).getAllByText("Extra")).toHaveLength(1);
});
