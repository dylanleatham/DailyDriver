// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { markLearned } from "../src/api.js";
import { TodayPage } from "../src/TodayPage.js";

const learnedCar = {
  id: 42,
  name: "Fixture GT",
  brand: "Fix",
  year_introduced: 1999,
  photo_url: "/photos/42.jpg",
};

function learnedJson(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function learnedHeader(
  init: RequestInit | undefined,
  name: string,
): string | null {
  return new Headers(init?.headers).get(name);
}

test("learnedapi", async () => {
  const fetchMock = vi.fn(() =>
    Promise.resolve(learnedJson({ state: "learned", car: learnedCar })),
  );
  vi.stubGlobal("fetch", fetchMock);
  await markLearned(42);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const [url, init] = fetchMock.mock.calls[0] as unknown as [
    unknown,
    RequestInit,
  ];
  expect(String(url)).toBe("/api/today/learned");
  expect(init.method).toBe("POST");
  expect(learnedHeader(init, "Content-Type")).toBe("application/json");
  expect(JSON.parse(String(init.body))).toEqual({ car_id: 42 });
});

test("learnedclick", async () => {
  const fetchMock = vi.fn((input: unknown, init?: RequestInit) => {
    const url = String(input);
    if (url === "/api/today/learned" && init?.method === "POST") {
      return Promise.resolve(
        learnedJson({ state: "learned", car: learnedCar }),
      );
    }
    return Promise.resolve(learnedJson({ state: "waiting", car: learnedCar }));
  });
  vi.stubGlobal("fetch", fetchMock);
  render(<TodayPage />);
  await userEvent.click(await screen.findByRole("button", { name: "Got it" }));
  await screen.findByText("Parked in your garage.");
  const posts = fetchMock.mock.calls.filter(
    ([, init]) => init?.method === "POST",
  );
  expect(posts).toHaveLength(1);
  const [url, init] = posts[0] as [unknown, RequestInit];
  expect(String(url)).toBe("/api/today/learned");
  expect(learnedHeader(init, "Content-Type")).toBe("application/json");
  expect(JSON.parse(String(init.body))).toEqual({ car_id: 42 });
});
