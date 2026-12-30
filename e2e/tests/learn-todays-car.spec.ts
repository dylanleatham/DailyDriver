import { expect, test } from "@playwright/test";

test(
  "open Today, click Got it and find the car in the garage",
  { tag: "@learn-todays-car" },
  async ({ page }) => {
    await page.goto("/");
    const heading = page.getByRole("heading", { level: 1 });
    await expect(heading).toBeVisible();
    const name = (await heading.innerText()).trim();
    expect(name).not.toBe("");
    await expect(page.getByRole("img", { name })).toHaveAttribute(
      "src",
      /^\/photos\//,
    );

    const gotIt = page.getByRole("button", { name: "Got it" });
    await expect(gotIt).toBeEnabled();
    await gotIt.click();

    // The page now shows the car as learned.
    await expect(page.getByText("Learned", { exact: true })).toBeVisible();
    await expect(gotIt).toHaveCount(0);

    await page.getByRole("link", { name: "Open garage" }).click();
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
