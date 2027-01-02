import { expect, test } from "@playwright/test";

// Runs in the 'garage' project, after learn-todays-car has learned a car.
test(
  "the garage shows the count line, the tiles and opens a car",
  { tag: "@browse-the-garage" },
  async ({ page }) => {
    await page.goto("/garage");

    const heading = page.getByRole("heading", {
      name: "Your garage",
      exact: true,
      level: 1,
    });
    await expect(heading).toBeVisible();

    // The count line comes before the heading in document order.
    const count = page.getByText(
      /^\d+ of \d+ cars · since [A-Z][a-z]+ \d{1,2}, \d{4}$/,
    );
    await expect(count).toBeVisible();
    const headingHandle = await heading.elementHandle();
    const countFirst = await count.evaluate(
      (el, h) =>
        Boolean(
          el.compareDocumentPosition(h as Node) &
            Node.DOCUMENT_POSITION_FOLLOWING,
        ),
      headingHandle,
    );
    expect(countFirst).toBe(true);

    const tiles = page
      .getByRole("list", { name: "Learned cars" })
      .getByRole("listitem");
    await expect(tiles.first()).toBeVisible();
    const n = await tiles.count();
    expect(n).toBeGreaterThan(0);

    // Each tile has a name, a photo and a learned date; newest first.
    const times: number[] = [];
    for (let i = 0; i < n; i++) {
      const tile = tiles.nth(i);
      const name = (
        await tile.getByRole("heading", { level: 2 }).innerText()
      ).trim();
      expect(name).not.toBe("");
      await expect(tile.getByRole("img", { name })).toHaveAttribute(
        "src",
        /^\/photos\//,
      );
      const learned = tile.getByText(/^Learned [A-Z][a-z]+ \d{1,2}, \d{4}$/);
      await expect(learned).toBeVisible();
      times.push(
        Date.parse((await learned.innerText()).replace(/^Learned /, "")),
      );
    }
    for (let i = 1; i < times.length; i++) {
      expect(times[i]).toBeLessThanOrEqual(times[i - 1]);
    }

    // Clicking the first tile opens that car's address.
    const link = tiles.first().getByRole("link");
    const id = await link.getAttribute("data-car-id");
    expect(id).toMatch(/^\d+$/);
    await link.click();
    await expect(page).toHaveURL(new RegExp(`/cars/${id}$`));
  },
);
