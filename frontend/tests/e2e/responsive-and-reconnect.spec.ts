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

test("the join QR stays visible and the start button follows the entire roster", async ({ page, request }) => {
  const created = page.waitForResponse(r => r.url().endsWith("/api/v1/matches") && r.status() === 201);
  const { code } = await createRoom(page, "vote_only", { playerCount: 5, situationCount: 6 });
  const url = (await created).url() + "/" + code + "/join";
  for (const displayName of ["Маша", "Никита", "Лена", "Саша".repeat(10)]) {
    expect((await request.post(url, { data: { displayName } })).ok()).toBe(true);
  }
  const start = page.getByRole("button", { name: "Начать игру" });
  await expect(start).toBeEnabled();
  const last = page.getByRole("listitem").filter({ hasText: "Саша" });
  await expect(last.getByRole("button", { name: "Убрать" })).toBeVisible();
  for (const [width, height] of [[1440, 1000], [768, 900], [390, 844], [320, 568]]) {
    await page.setViewportSize({ width, height });
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect(page.getByRole("img", { name: "QR-код для входа" })).toBeVisible();
    await expect(page.getByRole("button", { name: /QR/ })).toHaveCount(0);
    await expectNoDocumentOverflow(page);
    const row = await last.boundingBox();
    expect((await start.boundingBox())!.y).toBeGreaterThanOrEqual(row!.y + row!.height);
    await last.getByRole("button", { name: "Убрать" }).click({ trial: true });
    await start.click({ trial: true });
  }
});

test("responsive public pages do not overflow the document", async ({ browser, page, baseURL }) => {
  const room = await createRoom(page, "leader_only");
  const table = await openPublicTable(browser, baseURL!, room.code, devices["Desktop Chrome"]);
  try {
    for (const width of [320, 390, 768, 1440]) {
      const height = width === 360 ? 800 : 900;
      await page.setViewportSize({ width, height });
      await table.page.setViewportSize({ width, height });

      for (const path of ["/", "/create", `/match/${room.code}/lobby`]) {
        await page.goto(path);
        await expectNoDocumentOverflow(page);
        if (path === "/create") {
          await expect(page.getByRole("spinbutton", { name: "Мемов на руке", exact: true })).toBeVisible();
          await expect(page.getByRole("spinbutton", { name: "Количество ситуаций", exact: true })).toBeVisible();
          await page.getByText("Дополнительные настройки", { exact: true }).click();
          await expect(page.getByLabel("Время на раунд")).toBeVisible();
          await expect(page.getByText("60 секунд", { exact: true })).toBeVisible();
          await expectNoDocumentOverflow(page);
        }
        if (path.endsWith("/lobby")) {
          await expect(page.getByRole("img", { name: "QR-код для входа" })).toBeVisible();
          await expectNoDocumentOverflow(page);
          const collision = await page.locator(".invite-block").evaluate((block) => {
            const code = block.querySelector(".invite-code")!.getBoundingClientRect();
            const controls = block.querySelector(".invite-share-controls")!.getBoundingClientRect();
            return code.left < controls.right && code.right > controls.left && code.top < controls.bottom && code.bottom > controls.top;
          });
          expect(collision).toBe(false);
        }
      }

      await table.page.goto(`/match/${room.code}/table`);
      await expect(table.page.getByRole("img", { name: "QR-код для входа" })).toBeVisible();
      await expect(table.page.getByRole("button", { name: /QR/ })).toHaveCount(0);
      await expectNoDocumentOverflow(table.page);
    }
  } finally {
    await table.context.close();
  }
});
