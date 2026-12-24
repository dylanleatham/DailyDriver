import { afterEach, describe, expect, it, vi } from "vitest";

import { greeting, render, type Target } from "../src/app.js";

describe("render", () => {
  it("writes the greeting into the target", () => {
    const target: Target = { textContent: null };
    render(target, "my-app");
    expect(target.textContent).toBe("my-app is running.");
  });
});

describe("main", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it("renders into the app element", async () => {
    const root: Target = { textContent: null };
    vi.stubGlobal("document", {
      title: "my-app",
      getElementById: (id: string) => (id === "app" ? root : null),
    });
    await import("../src/main.js");
    expect(root.textContent).toBe(greeting("my-app"));
  });

  it("renders nothing without an app element", async () => {
    const getElementById = vi.fn<(id: string) => null>(() => null);
    vi.stubGlobal("document", { title: "my-app", getElementById });
    await import("../src/main.js");
    expect(getElementById).toHaveBeenCalledWith("app");
  });
});
