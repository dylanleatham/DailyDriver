import { expect, test } from "@playwright/test";

test(
  "meet today's car, retry a failed Got it and find the car in the garage",
  { tag: "@learn-todays-car" },
  async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-12-15T07:30:00Z"));

    // Fail only the first Got it; every later one reaches the server.
    let learnedPosts = 0;
    await page.route("**/api/today/learned", async (route) => {
      if (route.request().method() === "POST" && learnedPosts++ === 0) {
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({
            error: { code: "internal", message: "boom" },
          }),
        });
        return;
      }
      await route.continue();
    });

    await page.goto("/");

    const slide = page.locator("[data-slide=main]");
    await expect(slide.locator("[data-field=eyebrow]")).toHaveText(
      "Monday, December 14 · Car of the day",
    );

    const heading = slide.getByRole("heading", { level: 1 });
    await expect(heading).toBeVisible();
    const name = (await heading.innerText()).trim();
    expect(name).not.toBe("");
    await expect(slide.getByRole("img", { name })).toHaveAttribute(
      "src",
      /^\/photos\//,
    );

    for (const label of ["Brand", "Introduced", "Type", "Price"]) {
      await expect(slide.getByText(label, { exact: true })).toBeVisible();
    }
    const price = slide.locator("[data-field=price]");
    await expect(price).toHaveText(/^(\$[\d,]+|No longer sold|Price not recorded)$/);

    const credit = slide.locator("[data-field=credit]");
    if ((await credit.count()) > 0) {
      await expect(credit).toHaveText(/^Photo: /);
    }

    const gotIt = slide.getByRole("button", { name: "Got it" });
    await expect(gotIt).toBeEnabled();
    await expect(slide.getByRole("button")).toHaveCount(1);

    // First Got it fails: the car stays and can be retried.
    await gotIt.click();
    await expect(slide.getByRole("alert")).toHaveText(
      "Couldn't park this car. Try Got it again.",
    );
    await expect(heading).toHaveText(name);
    await expect(gotIt).toBeEnabled();
    await expect(slide.getByText("Parked in your garage.")).toHaveCount(0);

    // Second Got it succeeds.
    await gotIt.click();
    await expect(slide.getByText("Parked in your garage.")).toBeVisible();
    await expect(slide.getByRole("alert")).toHaveCount(0);
    await expect(gotIt).toHaveCount(0);
    expect(learnedPosts).toBe(2);

    await slide.getByRole("link", { name: "Open garage" }).click();
    await expect(page).toHaveURL(/\/garage$/);
    await expect(page.getByRole("heading", { name: "Garage" })).toBeVisible();

    const tile = page
      .getByRole("list", { name: "Learned cars" })
      .getByRole("listitem")
      .filter({ has: page.getByRole("heading", { name, level: 2 }) });
    await expect(tile).toBeVisible();
    await expect(tile.getByRole("img", { name })).toHaveAttribute(
      "src",
      /^\/photos\//,
    );
  },
);
