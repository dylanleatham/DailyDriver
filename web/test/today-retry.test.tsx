// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { TodayPage } from "../src/TodayPage.js";

const retryCar = {
  id: 7,
  name: "Retry Roadster",
  brand: "Testla",
  year_introduced: 1999,
  photo_url: "/photos/retry.jpg",
};

function retryJson(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("retryclearsalert", async () => {
  let posts = 0;
  let release: (r: Response) => void = () => undefined;
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    const url = String(input);
    if (method === "POST" && url.includes("/api/today/learned")) {
      posts += 1;
      if (posts === 1) {
        return Promise.resolve(
          retryJson(500, {
            error: { code: "internal", message: "first attempt exploded" },
          }),
        );
      }
      return new Promise<Response>((resolve) => {
        release = resolve;
      });
    }
    return Promise.resolve(retryJson(200, { state: "waiting", car: retryCar }));
  });
  vi.stubGlobal("fetch", fetchMock);

  const user = userEvent.setup();
  render(<TodayPage />);

  await user.click(await screen.findByRole("button", { name: "Got it" }));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("Couldn't park this car. Try Got it again.");

  // Retry: the second request is still pending, the old alert must be gone.
  await user.click(await screen.findByRole("button", { name: "Got it" }));
  await waitFor(() => expect(posts).toBe(2));
  expect(screen.queryByRole("alert")).toBeNull();

  release(retryJson(200, { state: "learned", car: retryCar }));

  await screen.findByText("Parked in your garage.");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
  expect(screen.getByRole("link", { name: "Open garage" })).toBeTruthy();
});
