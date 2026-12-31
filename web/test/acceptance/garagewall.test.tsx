// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function garagewallCar(id: number, extra = false, name = `Car ${id}`) {
  return {
    id,
    name,
    brand: "Buick",
    year_introduced: 1963,
    photo_url: `/photos/c${id}.jpg`,
    learned_at: "2026-12-22T17:00:00Z",
    extra,
  };
}

function garagewallStub(cars: unknown[]) {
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
}

test("tilecontent", async () => {
  garagewallStub([
    {
      id: 5,
      name: "Buick Riviera",
      brand: "Buick",
      year_introduced: 1963,
      photo_url: "/photos/riviera.jpg",
      learned_at: "2026-12-22T17:00:00Z",
      extra: false,
    },
  ]);
  render(<GaragePage />);
  const list = await screen.findByRole("list", { name: "Learned cars" });
  const items = within(list).getAllByRole("listitem");
  expect(items).toHaveLength(1);
  const tile = within(items[0] as HTMLElement);
  const img = tile.getByRole("img", { name: "Buick Riviera" });
  expect(img.getAttribute("src")).toBe("/photos/riviera.jpg");
  expect(
    tile.getByRole("heading", { level: 2, name: "Buick Riviera" }),
  ).toBeTruthy();
  expect(tile.getByText("Buick")).toBeTruthy();
  expect(tile.getByText("1963")).toBeTruthy();
  expect(tile.getByText("Learned December 22, 2026")).toBeTruthy();
});

test("extratag", async () => {
  garagewallStub([garagewallCar(1, true), garagewallCar(2, false)]);
  render(<GaragePage />);
  const items = await screen.findAllByRole("listitem");
  expect(items).toHaveLength(2);
  const [a, b] = items as HTMLElement[];
  expect(within(a as HTMLElement).getAllByText("Extra")).toHaveLength(1);
  expect(within(b as HTMLElement).queryByText("Extra")).toBeNull();
});

test("tilelink", async () => {
  garagewallStub([garagewallCar(42, false, "Buick Riviera")]);
  render(<GaragePage />);
  const items = await screen.findAllByRole("listitem");
  const links = within(items[0] as HTMLElement).getAllByRole("link");
  expect(links).toHaveLength(1);
  const link = links[0] as HTMLElement;
  expect(link.getAttribute("href")).toBe("/cars/42");
  expect(link.textContent).toContain("Buick Riviera");
  expect(
    screen.getByRole("link", { name: /Buick Riviera/ }).getAttribute("href"),
  ).toBe("/cars/42");
});

test("lazyphotos", async () => {
  garagewallStub(Array.from({ length: 30 }, (_, i) => garagewallCar(i + 1)));
  render(<GaragePage />);
  const imgs = await screen.findAllByRole("img");
  expect(imgs).toHaveLength(30);
  for (const img of imgs) {
    expect(img.getAttribute("loading")).toBe("lazy");
    expect((img as HTMLElement).style.objectFit).toBe("contain");
    const mount = img.parentElement as HTMLElement;
    expect(mount.style.aspectRatio.replace(/\s+/g, "")).toBe("3/2");
  }
});

test("continuous", async () => {
  garagewallStub(Array.from({ length: 150 }, (_, i) => garagewallCar(i + 1)));
  render(<GaragePage />);
  const list = await screen.findByRole("list", { name: "Learned cars" });
  expect(within(list).getAllByRole("listitem")).toHaveLength(150);
  expect(screen.queryByRole("navigation")).toBeNull();
  for (const name of [/next/i, /previous/i, /^\d+$/, /^page \d+/i]) {
    expect(screen.queryByRole("link", { name })).toBeNull();
    expect(screen.queryByRole("button", { name })).toBeNull();
  }
});
