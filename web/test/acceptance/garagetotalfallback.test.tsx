// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("totalfallback", async () => {
  const cars = [1, 2].map((id) => ({
    id,
    name: `Car ${id}`,
    brand: "Brand",
    year_introduced: 1970,
    photo_url: `/photos/${id}.jpg`,
    learned_at: new Date(Date.UTC(2026, 11, 20 + id, 18)).toISOString(),
    extra: false,
  }));
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ cars }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  render(<GaragePage />);
  await screen.findByText("2 of 2 cars · since December 21, 2026");
});
