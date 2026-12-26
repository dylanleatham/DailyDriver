import { expect, test } from "@playwright/test";

test(
  "open Today, click Got it and find the car in the garage",
  { tag: "@learn-todays-car" },
  async ({ page }) => {
    await page.goto("/");
    const name = (await page.locator("h1").innerText()).trim();
    await expect(page.locator("img")).toHaveAttribute("src", /^\/photos\//);

    await page.getByRole("button", { name: "Got it" }).click();
    await expect(page.getByRole("button", { name: "Got it" })).toHaveCount(0);
    const link = page.getByRole("link", { name: "Open garage" });
    await expect(link).toBeVisible();

    await link.click();
    await expect(
      page.locator("li[data-testid=car-tile] h2", { hasText: name }),
    ).toBeVisible();
  },
);
