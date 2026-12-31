// @vitest-environment jsdom
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { GOT_IT_ERROR, LOADING } from "../../src/copy.js";
import { TodayPage } from "../../src/TodayPage.js";
import "../../src/today.css";

const tmCar = {
  id: 7,
  name: "Fixture Coupe A",
  brand: "Fixture Motors",
  year_introduced: 1999,
  photo_url: "/photos/fixture-coupe-a-abc.png",
  summary: "A small two-door coupe built for tidy commuting.",
  kind: "Coupe",
  in_production: true,
  new_price_usd: 30000,
  photo_credit: "Jane Doe",
  photo_source: "Wikimedia Commons",
  photo_license: "CC BY-SA 4.0",
};

function tmJson(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function tmStubFetch(
  handler: (method: string, url: string) => Promise<Response>,
) {
  const fn = vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
    handler((init?.method ?? "GET").toUpperCase(), String(input)),
  );
  vi.stubGlobal("fetch", fn);
  return fn;
}

function tmField(name: string): HTMLElement | null {
  return document.querySelector(`[data-field="${name}"]`);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

test("mainfacts", async () => {
  tmStubFetch(() => Promise.resolve(tmJson({ state: "waiting", car: tmCar })));
  render(createElement(TodayPage));

  const heading = await screen.findByRole("heading", { level: 1 });
  expect(heading.textContent).toBe(tmCar.name);

  const img = document.querySelector(".slide-mount img") as HTMLImageElement;
  expect(img).not.toBeNull();
  expect(img.getAttribute("src")).toBe(tmCar.photo_url);
  expect(img.getAttribute("alt")).toContain(tmCar.name);

  expect(tmField("eyebrow")?.textContent ?? "").not.toBe("");
  expect(tmField("brand")?.textContent).toBe(tmCar.brand);
  expect(tmField("year")?.textContent).toBe("1999");
  expect(tmField("kind")?.textContent).toBe("Coupe");
  expect(tmField("price")?.textContent).toBe("$30,000");
  expect(tmField("summary")?.textContent).toBe(tmCar.summary);
  expect(tmField("credit")?.textContent).toContain("Jane Doe");

  const button = screen.getByRole("button", {
    name: "Got it",
  }) as HTMLButtonElement;
  expect(button.disabled).toBe(false);
  // Nothing but Got it is a button: no reveal control.
  expect(screen.getAllByRole("button")).toHaveLength(1);
});

test("eyebrowdate", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-15T07:30:00Z"));
  tmStubFetch(() => Promise.resolve(tmJson({ state: "waiting", car: tmCar })));
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(tmField("eyebrow")?.textContent).toBe(
    "Monday, December 14 · Car of the day",
  );
});

test("pricetext", async () => {
  tmStubFetch(() => Promise.resolve(tmJson({ state: "waiting", car: tmCar })));
  const first = render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(tmField("price")?.textContent).toBe("$30,000");
  first.unmount();
  cleanup();

  tmStubFetch(() =>
    Promise.resolve(
      tmJson({
        state: "waiting",
        car: { ...tmCar, in_production: false, new_price_usd: null },
      }),
    ),
  );
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(tmField("price")?.textContent).toBe("No longer sold");
});

function tmRuleValue(selector: string, prop: string): string | null {
  for (const sheet of Array.from(document.styleSheets)) {
    for (const rule of Array.from(sheet.cssRules) as CSSStyleRule[]) {
      if (rule.selectorText?.replace(/\s+/g, " ").trim() !== selector) continue;
      const v = rule.style.getPropertyValue(prop);
      if (v) return v.trim();
      const m = new RegExp(`(?:^|[;{\\s])${prop}\\s*:\\s*([^;}]+)`).exec(
        rule.cssText,
      );
      if (m) return m[1]!.trim();
    }
  }
  return null;
}

test("photowindow", async () => {
  tmStubFetch(() => Promise.resolve(tmJson({ state: "waiting", car: tmCar })));
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });

  const windowEl = tmField("photo-window") as HTMLElement;
  expect(windowEl.classList.contains("photo-window")).toBe(true);
  expect(
    tmRuleValue(".photo-window", "aspect-ratio")?.replace(/\s+/g, ""),
  ).toBe("3/2");
  expect(tmRuleValue(".photo-window img", "object-fit")).toBe("contain");

  const img = windowEl.querySelector("img") as HTMLImageElement;
  expect(img).not.toBeNull();
  // Nothing over the photo.
  expect(windowEl.children).toHaveLength(1);

  const mount = document.querySelector(".slide-mount") as HTMLElement;
  let el: HTMLElement | null = img;
  while (el) {
    expect(el.style.filter).toBe("");
    expect(["", "normal"]).toContain(el.style.mixBlendMode);
    for (const sheet of Array.from(document.styleSheets)) {
      for (const rule of Array.from(sheet.cssRules) as CSSStyleRule[]) {
        if (!rule.selectorText) continue;
        let matches: boolean;
        try {
          matches = el.matches(rule.selectorText);
        } catch {
          matches = false;
        }
        if (!matches) continue;
        const filter = rule.style.getPropertyValue("filter");
        expect(filter === "" || filter === "none").toBe(true);
        const blend = rule.style.getPropertyValue("mix-blend-mode");
        expect(blend === "" || blend === "normal").toBe(true);
      }
    }
    if (el === mount) break;
    el = el.parentElement;
  }
});

test("creditline", async () => {
  tmStubFetch(() => Promise.resolve(tmJson({ state: "waiting", car: tmCar })));
  render(createElement(TodayPage));
  await screen.findByRole("heading", { level: 1 });
  expect(tmField("credit")?.textContent).toBe(
    "Photo: Jane Doe · Wikimedia Commons, CC BY-SA 4.0",
  );
});

test("loadingmount", async () => {
  let release: (r: Response) => void = () => {};
  const pending = new Promise<Response>((resolve) => {
    release = resolve;
  });
  tmStubFetch(() => pending);
  render(createElement(TodayPage));

  const mount = document.querySelector(
    'article.slide-mount[data-slide="main"]',
  ) as HTMLElement;
  expect(mount).not.toBeNull();
  const windowBefore = mount.querySelector(".photo-window") as HTMLElement;
  expect(windowBefore).not.toBeNull();
  expect(
    tmRuleValue(".photo-window", "aspect-ratio")?.replace(/\s+/g, ""),
  ).toBe("3/2");
  expect(windowBefore.textContent).toContain(LOADING);

  release(tmJson({ state: "waiting", car: tmCar }));
  await screen.findByRole("heading", { level: 1 });

  const mountAfter = document.querySelector(
    'article.slide-mount[data-slide="main"]',
  );
  expect(mountAfter).toBe(mount);
  expect(document.body.contains(mount)).toBe(true);
  expect(mount.querySelector("img")?.getAttribute("src")).toBe(tmCar.photo_url);
  expect(within(mount).getByRole("heading", { level: 1 }).textContent).toBe(
    tmCar.name,
  );
});

test("gotitfails", async () => {
  let posts = 0;
  tmStubFetch((method, url) => {
    if (method === "POST" && url.includes("/api/today/learned")) {
      posts += 1;
      if (posts === 1) {
        return Promise.resolve(
          tmJson({ error: { code: "internal", message: "boom" } }, 500),
        );
      }
      return Promise.resolve(tmJson({ state: "learned", car: tmCar }));
    }
    return Promise.resolve(tmJson({ state: "waiting", car: tmCar }));
  });
  const user = userEvent.setup();
  render(createElement(TodayPage));

  await user.click(await screen.findByRole("button", { name: "Got it" }));

  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain(GOT_IT_ERROR);
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
    tmCar.name,
  );
  expect(document.querySelector(".slide-mount img")).not.toBeNull();
  expect(screen.queryByText("Parked in your garage.")).toBeNull();
  const again = (await screen.findByRole("button", {
    name: "Got it",
  })) as HTMLButtonElement;
  await waitFor(() => expect(again.disabled).toBe(false));

  await user.click(again);

  await screen.findByText("Parked in your garage.");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(posts).toBe(2);
  expect(screen.queryByRole("button", { name: "Got it" })).toBeNull();
});
