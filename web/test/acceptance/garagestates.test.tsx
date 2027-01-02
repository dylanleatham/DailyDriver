// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("emptystate", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ total_cars: 12, cars: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  render(<GaragePage />);
  await screen.findByText("Your first car is waiting on Today.");
  expect(
    screen.getByRole("link", { name: "Go to Today" }).getAttribute("href"),
  ).toBe("/");
  expect(screen.queryAllByRole("listitem")).toHaveLength(0);
  expect(screen.queryAllByTestId("car-tile")).toHaveLength(0);
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

test("retryloads", async () => {
  const cars = [1, 2].map((id) => ({
    id,
    name: `Car ${id}`,
    brand: "B",
    year_introduced: 1970,
    photo_url: `/photos/${id}.jpg`,
    learned_at: "2026-12-22T17:00:00Z",
    extra: false,
  }));
  let n = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      n += 1;
      if (n === 1) {
        return new Response(
          JSON.stringify({ error: { code: "internal", message: "boom" } }),
          { status: 500, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(JSON.stringify({ total_cars: 5, cars }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  render(<GaragePage />);
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("Your garage didn't load.");
  await userEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  await waitFor(() => expect(screen.getAllByRole("listitem")).toHaveLength(2));
  expect(n).toBe(2);
});
