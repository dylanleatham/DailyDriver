// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function garagefetchCall(input: unknown, init?: RequestInit) {
  let url = "";
  let method = init?.method ?? "GET";
  if (typeof input === "string") {
    url = input;
  } else if (input instanceof URL) {
    url = input.pathname + input.search;
  } else if (input instanceof Request) {
    url = new URL(input.url).pathname;
    method = init?.method ?? input.method;
  }
  return { url, method: method.toUpperCase() };
}

function garagefetchStub(cars: unknown[]) {
  const fn = vi.fn<(input: unknown, init?: RequestInit) => Promise<Response>>(
    () =>
      Promise.resolve(
        new Response(JSON.stringify({ total_cars: 5, cars }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
  );
  vi.stubGlobal("fetch", fn);
  return fn;
}

const garagefetchCar = {
  id: 1,
  name: "Fixture Coupe A",
  brand: "Fixture",
  year_introduced: 1999,
  photo_url: "/photos/a.png",
  learned_at: "2026-12-24T19:07:20.661Z",
};

function garagefetchSettle(ms = 60) {
  return new Promise((r) => setTimeout(r, ms));
}

test("onegetwithcars", async () => {
  const fn = garagefetchStub([garagefetchCar]);
  const view = render(createElement(GaragePage));
  await screen.findByText("Fixture Coupe A");
  await garagefetchSettle();
  view.rerender(createElement(GaragePage));
  await garagefetchSettle();
  expect(fn).toHaveBeenCalledTimes(1);
  const [input, init] = fn.mock.calls[0] as [unknown, RequestInit | undefined];
  expect(garagefetchCall(input, init)).toEqual({
    url: "/api/garage",
    method: "GET",
  });
});

test("onegetwhenempty", async () => {
  const fn = garagefetchStub([]);
  render(createElement(GaragePage));
  await screen.findByText("Your first car is waiting on Today.");
  await garagefetchSettle();
  expect(fn).toHaveBeenCalledTimes(1);
  const [input, init] = fn.mock.calls[0] as [unknown, RequestInit | undefined];
  expect(garagefetchCall(input, init).url).toBe("/api/garage");
});
