import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { TodayPage } from "../../src/TodayPage";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("waitingnull", async () => {
  const errors: unknown[] = [];
  const onError = (e: ErrorEvent) => errors.push(e.error);
  window.addEventListener("error", onError);
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ state: "waiting", car: null }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );

  render(<TodayPage />);

  expect(await screen.findByText("No car is waiting.")).toBeTruthy();
  const link = screen.getByRole("link", { name: "Open garage" });
  expect(link.getAttribute("href")).toBe("/garage");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
  expect(screen.queryByText("Loading…")).toBeNull();
  window.removeEventListener("error", onError);
  expect(errors).toEqual([]);
});
