// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { getToday, markLearned } from "../src/api.js";
import { TodayPage } from "../src/TodayPage.js";

function apiErrorsStub(status: number, body: string, type: string): void {
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      Promise.resolve(
        new Response(body, { status, headers: { "Content-Type": type } }),
      ),
    ),
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("apierrors_nonjson_client", async () => {
  apiErrorsStub(502, "Bad Gateway", "text/plain");
  await expect(getToday()).rejects.toThrow(
    expect.objectContaining({ message: "Request failed (502)" }),
  );
});

test("apierrors_json_client", async () => {
  apiErrorsStub(409, '{"error":{"message":"nope"}}', "application/json");
  await expect(markLearned(1)).rejects.toThrow(
    expect.objectContaining({ message: "nope" }),
  );
});

test("apierrors_nonjson_alert", async () => {
  apiErrorsStub(502, "Bad Gateway", "text/plain");
  render(<TodayPage />);
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("Request failed (502)");
});

test("apierrors_json_alert", async () => {
  apiErrorsStub(409, '{"error":{"message":"nope"}}', "application/json");
  render(<TodayPage />);
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("nope");
});
