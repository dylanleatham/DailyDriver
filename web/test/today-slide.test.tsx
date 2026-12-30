// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { TodayPage } from "../src/TodayPage.js";

const slideCar = {
  id: 3,
  name: "Slide Wagon",
  brand: "Slide",
  year_introduced: 1990,
  photo_url: "/photos/slide.jpg",
  summary: "A wagon.",
  kind: "Wagon",
  in_production: true,
  new_price_usd: 30000,
  photo_credit: "Jane",
  photo_source: "Wikimedia Commons",
  photo_license: "CC BY 4.0",
};

function slideJson(body: unknown): Response {
  return new Response(JSON.stringify(body), { status: 200 });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("slide keeps one mount, shows facts and focuses Open garage", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn((_u: unknown, init?: RequestInit) =>
      Promise.resolve(
        slideJson({
          state: init?.method === "POST" ? "learned" : "waiting",
          car: slideCar,
        }),
      ),
    ),
  );
  const { container } = render(<TodayPage />);
  const mount = container.querySelector("[data-slide=main]");
  expect(mount).not.toBeNull();
  expect(container.querySelector(".photo-window")?.textContent).toBe(
    "Loading today's car…",
  );
  await screen.findByRole("heading", { level: 1 });
  expect(container.querySelector("[data-slide=main]")).toBe(mount);
  expect(container.querySelector("[data-field=price]")?.textContent).toBe(
    "$30,000",
  );
  expect(container.querySelector("[data-field=credit]")?.textContent).toBe(
    "Photo: Jane · Wikimedia Commons, CC BY 4.0",
  );
  expect(container.querySelector(".photo-window img")).not.toBeNull();
  await userEvent.click(screen.getByRole("button", { name: "Got it" }));
  const link = await screen.findByRole("link", { name: "Open garage" });
  expect(document.activeElement).toBe(link);
  expect(container.querySelector("[data-slide=main]")).toBe(mount);
  expect(screen.getByRole("status").textContent).toBe("Parked in your garage.");
});
