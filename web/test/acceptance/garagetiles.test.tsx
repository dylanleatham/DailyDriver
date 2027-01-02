// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage";

const garageTiles = () =>
  document.querySelectorAll("li[data-testid='car-tile']");
const garageEmptyText = "Your first car is waiting on Today.";

function garageCar(id: number, name: string) {
  return {
    id,
    name,
    brand: "Brand",
    year_introduced: 1970,
    photo_url: `/photos/${id}.jpg`,
    learned_at: "2026-12-24T19:07:20.661Z",
  };
}

function garageStub(impl: () => Promise<Response>) {
  const fetchMock = vi.fn(impl);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("twotiles", async () => {
  garageStub(() =>
    Promise.resolve(
      new Response(
        JSON.stringify({
          cars: [garageCar(1, "Alpha GT"), garageCar(2, "Beta RS")],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ),
  );
  render(<GaragePage />);
  await waitFor(() => expect(garageTiles()).toHaveLength(2));
  expect(screen.queryByText(garageEmptyText)).toBeNull();
  expect(screen.getByRole("heading", { name: "Alpha GT" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Beta RS" })).toBeTruthy();
});

test("pending", async () => {
  const fetchMock = garageStub(() => new Promise<Response>(() => {}));
  render(<GaragePage />);
  await waitFor(() => expect(fetchMock).toHaveBeenCalled());
  await new Promise((r) => setTimeout(r, 50));
  expect(screen.queryByText(garageEmptyText)).toBeNull();
  expect(garageTiles()).toHaveLength(0);
});

test("empty", async () => {
  garageStub(() =>
    Promise.resolve(
      new Response(JSON.stringify({ total_cars: 5, cars: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
  render(<GaragePage />);
  await screen.findByText(garageEmptyText);
  expect(garageTiles()).toHaveLength(0);
});
