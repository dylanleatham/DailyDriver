// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { App } from "../../src/App.js";

const approutingCar = {
  id: 7,
  name: "Mazda MX-5 Miata",
  brand: "Mazda",
  year_introduced: 1989,
  photo_url: "/photos/mx5.jpg",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.history.pushState({}, "", "/");
});

test("todaypath", async () => {
  window.history.pushState({}, "", "/");
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      Promise.resolve(
        new Response(JSON.stringify({ state: "waiting", car: approutingCar }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    ),
  );
  render(<App />);
  expect(
    await screen.findByRole("heading", { name: approutingCar.name }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Got it" })).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "Not found" })).toBeNull();
});
