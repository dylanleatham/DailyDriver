// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { EMPTY_CATALOG, LOADING } from "../../src/copy.js";
import { TodayPage } from "../../src/TodayPage.js";

const leCar = {
  id: 7,
  name: "Fixture Coupe A",
  brand: "Fixture Motors",
  year_introduced: 1999,
  photo_url: "/photos/fixture-coupe-a-abc.png",
  summary: "A small two-door coupe.",
  kind: "Coupe",
  in_production: true,
  new_price_usd: 30000,
  photo_credit: "Jane Doe",
  photo_source: "Wikimedia Commons",
  photo_license: "CC BY-SA 4.0",
};

function leStub(p: Promise<Response>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(() => p),
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("loadingnoempty", async () => {
  leStub(new Promise<Response>(() => {}));
  render(createElement(TodayPage));
  expect(screen.getByText(LOADING)).not.toBeNull();
  expect(EMPTY_CATALOG).toBe("No car is waiting.");
  expect(screen.queryByText("No car is waiting.")).toBeNull();
  expect(document.body.textContent).not.toContain("No car is waiting.");
});

test("loadingnogarage", async () => {
  leStub(new Promise<Response>(() => {}));
  render(createElement(TodayPage));
  expect(screen.getByText(LOADING)).not.toBeNull();
  expect(screen.queryByRole("link", { name: "Open garage" })).toBeNull();
  expect(screen.queryByText("Open garage")).toBeNull();
  expect(document.querySelector('a[href="/garage"]')).toBeNull();
});

test("waitingnoempty", async () => {
  leStub(
    Promise.resolve(
      new Response(JSON.stringify({ state: "waiting", car: leCar }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(screen.queryByText("No car is waiting.")).toBeNull();
  expect(document.body.textContent).not.toContain("No car is waiting.");
});

test("waitingnogarage", async () => {
  leStub(
    Promise.resolve(
      new Response(JSON.stringify({ state: "waiting", car: leCar }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(screen.queryByRole("link", { name: "Open garage" })).toBeNull();
  expect(screen.queryByText("Open garage")).toBeNull();
  expect(document.querySelector('a[href="/garage"]')).toBeNull();
});
