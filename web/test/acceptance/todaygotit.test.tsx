// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { TodayPage } from "../../src/TodayPage.js";

const todayGotItCar = {
  id: 7,
  name: "Fixture Coupe A",
  brand: "Fixture",
  year_introduced: 1999,
  photo_url: "/photos/fixture-coupe-a-abc.png",
};

function todayGotItJson(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("gotitdisabled", async () => {
  let posts = 0;
  let release: (r: Response) => void = () => {};
  const pending = new Promise<Response>((resolve) => {
    release = resolve;
  });
  const fetchMock = vi.fn(
    (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
      const method = (init?.method ?? "GET").toUpperCase();
      const url = String(input);
      if (method === "POST" && url.includes("/api/today/learned")) {
        posts += 1;
        return pending;
      }
      return Promise.resolve(
        todayGotItJson({ state: "waiting", car: todayGotItCar }),
      );
    },
  );
  vi.stubGlobal("fetch", fetchMock);

  const user = userEvent.setup();
  render(createElement(TodayPage));

  const button = await screen.findByRole("button", { name: "Got it" });
  expect((button as HTMLButtonElement).disabled).toBe(false);

  await user.click(button);
  await waitFor(() => expect(posts).toBe(1));

  // Before the response arrives the button is disabled.
  const during = screen.getByRole("button", {
    name: "Got it",
  }) as HTMLButtonElement;
  expect(during.disabled).toBe(true);

  // A second click sends no second POST.
  await user.click(during);
  await user.click(during);
  expect(posts).toBe(1);

  release(todayGotItJson({ state: "learned", car: todayGotItCar }));
  await screen.findByText("Parked in your garage.");
  expect(posts).toBe(1);
  expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
});
