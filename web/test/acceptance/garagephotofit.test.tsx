// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { GaragePage } from "../../src/GaragePage";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("photofit", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      Promise.resolve(
        new Response(
          JSON.stringify({
            total_cars: 3,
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
      ),
    ),
  );
  render(<GaragePage />);
  const img = (await screen.findByAltText("Alpha GT")) as HTMLImageElement;
  expect(img.style.objectFit).toBe("contain");
});
