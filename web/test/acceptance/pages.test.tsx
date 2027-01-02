// @vitest-environment jsdom
import packageJson from "../../package.json?raw";

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";
import { TodayPage } from "../../src/TodayPage.js";

const carX = {
  id: 7,
  name: "Fixture Coupe A",
  brand: "Fixture",
  year_introduced: 1999,
  photo_url: "/photos/fixture-coupe-a-0123456789ab.png",
};

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("today_shows_waiting_car", async () => {
  const fetchMock = vi.fn(async () =>
    json(200, { state: "waiting", car: carX }),
  );
  vi.stubGlobal("fetch", fetchMock);
  render(<TodayPage />);
  expect(
    await screen.findByRole("heading", { level: 1, name: carX.name }),
  ).toBeTruthy();
  const img = screen.getByRole("img", { name: carX.name });
  expect(img.getAttribute("src")).toBe(carX.photo_url);
  expect(screen.getByRole("button", { name: "Got it" })).toBeTruthy();
});

test("today_got_it_switches_to_learned", async () => {
  const calls: { url: string; method: string; body: string }[] = [];
  const fetchMock = vi.fn(async (input: unknown, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    calls.push({ url, method, body: String(init?.body ?? "") });
    if (method === "POST") return json(200, { state: "learned", car: carX });
    return json(200, { state: "waiting", car: carX });
  });
  vi.stubGlobal("fetch", fetchMock);
  render(<TodayPage />);
  const button = await screen.findByRole("button", { name: "Got it" });
  await userEvent.click(button);
  await waitFor(() => {
    expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
  });
  const link = screen.getByRole("link", { name: "Open garage" });
  expect(link.getAttribute("href")).toBe("/garage");
  const post = calls.find((c) => c.method === "POST");
  expect(post).toBeTruthy();
  expect(post?.url.endsWith("/api/today/learned")).toBe(true);
  expect(JSON.parse(post?.body ?? "{}")).toEqual({ car_id: carX.id });
});

test("today_learned_state_has_no_button", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => json(200, { state: "learned", car: carX })),
  );
  render(<TodayPage />);
  expect(
    await screen.findByRole("heading", { level: 1, name: carX.name }),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
  expect(screen.getByRole("link", { name: "Open garage" })).toBeTruthy();
});

test("garage_shows_tiles", async () => {
  const cars = [
    {
      ...carX,
      id: 1,
      name: "Fixture Coupe A",
      photo_url: "/photos/a-111111111111.png",
      learned_at: "2026-12-24T19:07:20.661Z",
    },
    {
      ...carX,
      id: 2,
      name: "Fixture Sedan B",
      photo_url: "/photos/b-222222222222.png",
      learned_at: "2026-12-23T19:07:20.661Z",
    },
    {
      ...carX,
      id: 3,
      name: "Fixture Wagon C",
      photo_url: "/photos/c-333333333333.png",
      learned_at: "2026-12-22T19:07:20.661Z",
    },
  ];
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => json(200, { total_cars: 10, cars })),
  );
  render(<GaragePage />);
  const list = await screen.findByRole("list", { name: "Learned cars" });
  await waitFor(() => {
    expect(list.querySelectorAll("li").length).toBe(3);
  });
  const items = Array.from(list.querySelectorAll("li"));
  items.forEach((li, i) => {
    expect(li.textContent).toContain(cars[i]?.name);
    expect(li.querySelector("img")?.getAttribute("src")).toBe(
      cars[i]?.photo_url,
    );
  });
  expect(
    screen.getByRole("heading", { level: 1, name: "Your garage" }),
  ).toBeTruthy();
});

test("garage_empty", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => json(200, { total_cars: 10, cars: [] })),
  );
  render(<GaragePage />);
  expect(
    await screen.findByText("Your first car is waiting on Today."),
  ).toBeTruthy();
  expect(
    screen.getByRole("link", { name: "Go to Today" }).getAttribute("href"),
  ).toBe("/");
  expect(screen.queryAllByRole("listitem").length).toBe(0);
});

test("unit_pages_exist", () => {
  expect(typeof TodayPage).toBe("function");
  expect(typeof GaragePage).toBe("function");
});

test("vite_react_typescript", () => {
  const sources = Object.keys(import.meta.glob("../../src/*.tsx"));
  expect(sources.includes("../../src/TodayPage.tsx")).toBe(true);
  expect(sources.includes("../../src/GaragePage.tsx")).toBe(true);
  const pkg = JSON.parse(packageJson);
  const deps = { ...pkg.dependencies, ...pkg.devDependencies };
  expect(deps.react).toBeTruthy();
  expect(deps.vite).toBeTruthy();
  expect(pkg.scripts.build).toContain("vite build");
});
