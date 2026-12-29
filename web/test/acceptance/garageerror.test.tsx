import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("garageerror", async () => {
  const fetchMock = vi.fn(
    async () =>
      new Response(JSON.stringify({ error: { message: "database down" } }), {
        status: 500,
        headers: { "Content-Type": "application/json" },
      }),
  );
  vi.stubGlobal("fetch", fetchMock);

  render(<GaragePage />);

  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("database down");
  expect(screen.queryAllByTestId("car-tile")).toHaveLength(0);
  expect(screen.queryAllByRole("img")).toHaveLength(0);
});
