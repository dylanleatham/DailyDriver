// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import * as slashesAppModule from "../../src/App.js";

const slashesCar = {
  id: 7,
  name: "Slashmobile",
  brand: "Acme",
  year_introduced: 1999,
  photo_url: "/photos/slash.jpg",
};

function slashesJson(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/garage")) {
        return Promise.resolve(
          slashesJson({
            total_cars: 5,
            cars: [{ ...slashesCar, learned_at: "2026-12-24T19:07:20.661Z" }],
          }),
        );
      }
      return Promise.resolve(
        slashesJson({ state: "waiting", car: slashesCar }),
      );
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function slashesRenderAt(path: string): void {
  window.history.pushState({}, "", window.location.origin + path);
  const mod = slashesAppModule as Record<string, unknown>;
  const App = (mod["App"] ?? mod["default"]) as () => React.ReactElement;
  render(<App />);
}

test("garage_double_slash", async () => {
  slashesRenderAt("/garage//");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Your garage" }),
  ).toBeTruthy();
  expect(screen.queryByText("Not found")).toBeNull();
});

test("today_double_slash", async () => {
  slashesRenderAt("//");
  expect(window.location.pathname).toBe("//");
  expect(await screen.findByRole("button", { name: "Got it" })).toBeTruthy();
  expect(screen.queryByText("Not found")).toBeNull();
  expect(screen.queryByRole("heading", { name: "Garage" })).toBeNull();
});
