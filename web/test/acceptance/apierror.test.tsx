// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { TodayPage } from "../../src/TodayPage.js";

const apierrorCar = {
  id: 7,
  name: "Fiat Panda",
  brand: "Fiat",
  year_introduced: 1980,
  photo_url: "/photos/panda.jpg",
};

function apierrorJson(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function apierrorAlertText(): Promise<string | null> {
  const alert = await screen.findByRole("alert");
  return alert.textContent;
}

test("emptybody", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => apierrorJson(500, {})),
  );
  render(createElement(TodayPage));
  expect(await apierrorAlertText()).toBe("Request failed (500)");
});

test("emptybodystatus", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => apierrorJson(502, {})),
  );
  render(createElement(TodayPage));
  expect(await apierrorAlertText()).toBe("Request failed (502)");
});

test("emptybodyonlearn", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_input: unknown, init?: { method?: string }) =>
      init?.method === "POST"
        ? apierrorJson(500, {})
        : apierrorJson(200, { state: "waiting", car: apierrorCar }),
    ),
  );
  render(createElement(TodayPage));
  const button = await screen.findByRole("button", { name: "Got it" });
  await userEvent.click(button);
  expect(await apierrorAlertText()).toBe(
    "Couldn't park this car. Try Got it again.",
  );
});

test("messagewins", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => apierrorJson(500, { error: { message: "boom" } })),
  );
  render(createElement(TodayPage));
  expect(await apierrorAlertText()).toBe("boom");
});
