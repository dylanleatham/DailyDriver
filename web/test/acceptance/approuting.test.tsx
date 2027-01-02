// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import * as appModule from "../../src/App";

const approutingMod = appModule as unknown as {
  App?: () => React.ReactElement;
  default?: () => React.ReactElement;
};
const ApprouteApp = (approutingMod.App ??
  approutingMod.default) as () => React.ReactElement;

const approutingCars = [
  {
    id: 3,
    name: "Zeta Coupe",
    brand: "Z",
    year_introduced: 2001,
    photo_url: "/photos/z-1.png",
    learned_at: "2026-12-24T19:07:20.661Z",
  },
  {
    id: 1,
    name: "Alpha Sedan",
    brand: "A",
    year_introduced: 1999,
    photo_url: "/photos/a-1.png",
    learned_at: "2026-12-23T19:07:20.661Z",
  },
  {
    id: 2,
    name: "Mid Wagon",
    brand: "M",
    year_introduced: 2010,
    photo_url: "/photos/m-1.png",
    learned_at: "2026-12-22T19:07:20.661Z",
  },
];

function approutingJson(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: unknown) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/api/garage"))
        return approutingJson({ total_cars: 9, cars: approutingCars });
      if (url.includes("/api/today"))
        return approutingJson({ state: "empty", car: null });
      return new Response("{}", { status: 404 });
    }),
  );
});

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
  render(<ApprouteApp />);
  expect(
    await screen.findByRole("heading", { name: approutingCar.name }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Got it" })).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "Not found" })).toBeNull();
});

async function approutingGarageAt(path: string) {
  window.history.pushState({}, "", path);
  render(<ApprouteApp />);
  const heading = await screen.findByRole("heading", {
    level: 1,
    name: "Your garage",
  });
  expect(heading).toBeTruthy();
  expect(screen.queryByText("Not found")).toBeNull();
  const tiles = await screen.findAllByTestId("car-tile");
  expect(tiles.map((t) => t.querySelector("h2")?.textContent)).toEqual([
    "Zeta Coupe",
    "Alpha Sedan",
    "Mid Wagon",
  ]);
  expect(tiles[0]?.querySelector("img")?.getAttribute("src")).toBe(
    "/photos/z-1.png",
  );
}

async function approutingNotFoundAt(path: string) {
  window.history.pushState({}, "", path);
  render(<ApprouteApp />);
  const heading = await screen.findByRole("heading", {
    level: 1,
    name: "Not found",
  });
  expect(heading).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "Garage" })).toBeNull();
  expect(screen.queryAllByTestId("car-tile")).toHaveLength(0);
  const links = screen.getAllByRole("link");
  expect(links.some((a) => a.getAttribute("href") === "/")).toBe(true);
}

test("garage", async () => {
  await approutingGarageAt("/garage");
});

test("garageslash", async () => {
  await approutingGarageAt("/garage/");
});

test("unknown", async () => {
  await approutingNotFoundAt("/nope");
});

test("unknownnested", async () => {
  await approutingNotFoundAt("/garage/extra");
});

test("unknowncase", async () => {
  await approutingNotFoundAt("/Garage");
});

test("unknownprefix", async () => {
  await approutingNotFoundAt("/garages");
});

test("root", async () => {
  window.history.pushState({}, "", "/");
  render(<ApprouteApp />);
  expect(await screen.findByText("No car is waiting.")).toBeTruthy();
  expect(screen.queryByText("Not found")).toBeNull();
  expect(screen.queryByRole("heading", { name: "Garage" })).toBeNull();
});
