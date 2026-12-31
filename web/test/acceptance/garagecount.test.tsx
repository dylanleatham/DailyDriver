// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function garagecountStub(body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
}

test("countline", async () => {
  const cars = Array.from({ length: 24 }, (_, i) => ({
    id: i + 1,
    name: `Car ${i + 1}`,
    brand: "Brand",
    year_introduced: 1970,
    photo_url: `/photos/${i + 1}.jpg`,
    learned_at: new Date(Date.UTC(2026, 11, 21 + (i % 5), 18)).toISOString(),
    extra: false,
  }));
  garagecountStub({ total_cars: 120, cars });
  render(<GaragePage />);
  const count = await screen.findByText(
    "24 of 120 cars · since December 21, 2026",
  );
  const h1 = screen.getByRole("heading", { level: 1, name: "Your garage" });
  expect(
    count.compareDocumentPosition(h1) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
});

test("countzero", async () => {
  garagecountStub({ total_cars: 120, cars: [] });
  render(<GaragePage />);
  await screen.findByText("0 of 120 cars");
  expect(screen.queryByText(/since/)).toBeNull();
  expect(
    screen.getByRole("heading", { level: 1, name: "Your garage" }),
  ).toBeTruthy();
});
