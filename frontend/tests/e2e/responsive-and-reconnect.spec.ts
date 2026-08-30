import { devices, expect, test } from "playwright/test";
import { createRoom, openPublicTable } from "./helpers";

async function expectNoDocumentOverflow(page: Parameters<typeof createRoom>[0]) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);
}

test("theme persists per device", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await page.getByRole("button", { name: "Включить тёмную тему" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.getByRole("button", { name: "Включить светлую тему" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
});

test("responsive public pages do not overflow the document", async ({ browser, page, baseURL }) => {
  const room = await createRoom(page, "leader_only");
  const table = await openPublicTable(browser, baseURL!, room.code, devices["Desktop Chrome"]);
  try {
    for (const width of [360, 768, 1440]) {
      const height = width === 360 ? 800 : 900;
      await page.setViewportSize({ width, height });
      await table.page.setViewportSize({ width, height });

      for (const path of ["/", "/create", `/match/${room.code}/lobby`]) {
        await page.goto(path);
        await expectNoDocumentOverflow(page);
      }

      await table.page.goto(`/match/${room.code}/table`);
      await expectNoDocumentOverflow(table.page);
    }
  } finally {
    await table.context.close();
  }
});
