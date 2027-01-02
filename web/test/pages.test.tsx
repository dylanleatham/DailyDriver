import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "../src/App";
import { GaragePage } from "../src/GaragePage";
import { TodayPage } from "../src/TodayPage";

const car = {
  id: 7,
  name: "Fixture Coupe A",
  brand: "Fixture",
  year_introduced: 1999,
  photo_url: "/photos/a-123.png",
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  history.pushState({}, "", "/");
});

describe("TodayPage", () => {
  it("shows the waiting car and learns it on Got it", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(json({ state: "waiting", car }))
      .mockResolvedValueOnce(json({ state: "learned", car }));
    vi.stubGlobal("fetch", fetchMock);
    render(<TodayPage />);
    expect(screen.getByText("Loading…")).toBeTruthy();
    expect((await screen.findByRole("heading", { level: 1 })).textContent).toBe(
      car.name,
    );
    expect(
      screen.getByRole("img", { name: car.name }).getAttribute("src"),
    ).toBe(car.photo_url);
    await userEvent.click(screen.getByRole("button", { name: "Got it" }));
    expect(await screen.findByText("Learned")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
    expect(
      screen.getByRole("link", { name: "Open garage" }).getAttribute("href"),
    ).toBe("/garage");
    const [url, init] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(url).toBe("/api/today/learned");
    expect(init.body).toBe(JSON.stringify({ car_id: 7 }));
  });

  it("shows the empty state", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(json({ state: "empty", car: null })),
    );
    render(<TodayPage />);
    expect(await screen.findByText("No car is waiting.")).toBeTruthy();
  });

  it("shows API errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          json({ error: { code: "internal", message: "boom" } }, 500),
        ),
    );
    render(<TodayPage />);
    expect((await screen.findByRole("alert")).textContent).toBe("boom");
  });
});

describe("GaragePage", () => {
  it("renders a tile per car", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          json({ cars: [{ ...car, learned_at: "2026-12-24T19:07:20.661Z" }] }),
        ),
    );
    render(<GaragePage />);
    const tiles = await screen.findAllByTestId("car-tile");
    expect(tiles).toHaveLength(1);
    expect(tiles[0]?.querySelector("h2")?.textContent).toBe(car.name);
  });

  it("says so when empty", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json({ cars: [] })));
    render(<GaragePage />);
    expect(
      await screen.findByText("Your first car is waiting on Today."),
    ).toBeTruthy();
  });
});

describe("App", () => {
  it("shows Not found for unknown paths", () => {
    history.pushState({}, "", "/nope");
    render(<App />);
    expect(screen.getByRole("heading", { name: "Not found" })).toBeTruthy();
  });

  it("routes /garage/ to the garage", () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json({ cars: [] })));
    history.pushState({}, "", "/garage/");
    render(<App />);
    expect(screen.getByRole("status").textContent).toBe("Loading your garage…");
  });
});
