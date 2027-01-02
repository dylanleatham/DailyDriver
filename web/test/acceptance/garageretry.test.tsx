// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const retryFail = () =>
  new Response(JSON.stringify({ error: { message: "down" } }), {
    status: 500,
    headers: { "Content-Type": "application/json" },
  });

test("retrytwice", async () => {
  const fetchMock = vi
    .fn()
    .mockImplementationOnce(async () => retryFail())
    .mockImplementationOnce(async () => retryFail())
    .mockImplementation(
      async () =>
        new Response(
          JSON.stringify({
            cars: [
              {
                id: 1,
                name: "Alpha GT",
                brand: "Brand",
                year_introduced: 1970,
                photo_url: "/photos/1.jpg",
                learned_at: "2026-12-24T19:07:20.661Z",
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
    );
  vi.stubGlobal("fetch", fetchMock);

  render(<GaragePage />);
  await screen.findByRole("alert");
  expect(fetchMock).toHaveBeenCalledTimes(1);

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
  await screen.findByRole("alert");
  const again = await screen.findByRole("button", { name: "Try again" });
  expect(screen.queryByText("Loading your garage…")).toBeNull();

  fireEvent.click(again);
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(3));
  await waitFor(() =>
    expect(
      document.querySelectorAll("li[data-testid='car-tile']"),
    ).toHaveLength(1),
  );
  expect(screen.queryByText("Loading your garage…")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});
