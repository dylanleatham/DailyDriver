// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { TodayPage } from "../../src/TodayPage.js";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("onegetonopen", async () => {
  const body = {
    state: "waiting",
    car: {
      id: 1,
      name: "Mazda MX-5",
      brand: "Mazda",
      year_introduced: 1989,
      photo_url: "/photos/mx5.jpg",
    },
  };
  const fetchMock = vi.fn<(...args: unknown[]) => Promise<Response>>(() =>
    Promise.resolve(
      new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);

  render(<TodayPage />);
  await screen.findByRole("heading", { level: 1, name: "Mazda MX-5" });
  // Let any stray second request happen.
  await new Promise((r) => setTimeout(r, 50));

  const calls = fetchMock.mock.calls.map((c) => {
    const input = c[0] as string | URL | Request;
    const init = c[1] as RequestInit | undefined;
    const url =
      typeof input === "string"
        ? input
        : input instanceof URL
          ? input.href
          : input.url;
    const method =
      init?.method ?? (input instanceof Request ? input.method : "GET");
    return { url, method: method.toUpperCase() };
  });
  expect(calls).toHaveLength(1);
  expect(calls[0]?.method).toBe("GET");
  expect(new URL(calls[0]?.url ?? "", "http://localhost").pathname).toBe(
    "/api/today",
  );
});
