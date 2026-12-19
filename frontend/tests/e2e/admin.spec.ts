import { expect, test, type Page } from "playwright/test";

// This suite creates and hides fixtures. Only run it on a disposable local stack.
test.describe("Admin workspace", () => {
  test.skip(
    ({ baseURL }) =>
      !baseURL ||
      new URL(baseURL).hostname !== "127.0.0.1" ||
      !process.env.E2E_ADMIN_USERNAME ||
      !process.env.E2E_ADMIN_PASSWORD,
    "Needs an isolated localhost admin fixture",
  );
  test.setTimeout(80000);
  async function signIn(page: Page, path: string) {
    await page.goto(path);
    await page.getByLabel("Логин").fill(process.env.E2E_ADMIN_USERNAME!);
    await page.getByLabel("Пароль", { exact: true }).fill(process.env.E2E_ADMIN_PASSWORD!);
    await page.getByRole("button", { name: "Войти" }).click();
    await expect(page.locator(".am-header h1")).toBeVisible();
  }
  test("deep links, history, reports and responsive lists", async ({ page }, info) => {
    await signIn(page, "/admin/games?period=all");
    await expect(page.getByText("Завершено игр")).toBeVisible();
    await page.getByText("7 дней").click();
    await expect(page).toHaveURL(/period=7/);
    await page.getByText("Топ-10", { exact: true }).click();
    await expect(page.getByText("Топ-10 за период")).toBeVisible();
    await page.screenshot({ path: info.outputPath("tops.png") });
    await page.getByRole("tab", { name: "Оценки" }).click();
    await expect(page.getByText(/Ситуации с тремя/)).toBeVisible();
    await page.reload();
    await expect(page.getByText(/Ситуации с тремя/)).toBeVisible();
    await page.getByRole("link", { name: /Мемы/ }).last().click();
    await expect(page).toHaveURL(/\/admin\/memes$/);
    await page.goBack();
    await expect(page).toHaveURL(/games\?period=7/);
    await page.reload();
    await expect(page.getByText("Завершено игр")).toBeVisible();
    for (const width of [1440, 390, 320]) {
      await page.setViewportSize({ width, height: 900 });
      for (const [path, name] of [
        ["", "Обзор"],
        ["/games", "Игры"],
        ["/memes", "Мемы"],
        ["/situations", "Ситуации"],
        ["/tags", "Теги"],
        ["/suggestions", "Предложения"],
      ]) {
        await page.goto("/admin" + path);
        await expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible();
        await expect(page.getByText("Загрузка…")).toHaveCount(0);
        await expect(page.locator(".ant-alert-error")).toHaveCount(0);
        await expect
          .poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), {
            message: path + " " + width,
          })
          .toBeLessThan(2);
        await page.screenshot({
          path: info.outputPath((path.slice(1) || "overview") + "-" + width + ".png"),
        });
      }
      if (width === 390) {
        await page.getByRole("button", { name: "Открыть меню" }).click();
        await page.getByRole("link", { name: /Игры/ }).click();
        await expect(page.getByText("Завершено игр")).toBeVisible();
        await page.getByRole("button", { name: "Тёмная тема" }).click();
        await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
      }
    }
  });
  test("upload, hide and restore a meme", async ({ page }) => {
    await signIn(page, "/admin/memes");
    await page.getByRole("button", { name: "Добавить мем" }).click();
    const name = "Проверка " + Date.now();
    await page.getByLabel("Название", { exact: true }).fill(name);
    const sample = await page.getByRole("dialog").screenshot();
    await page
      .locator('input[type="file"]')
      .setInputFiles({ name: "local.png", mimeType: "image/png", buffer: sample });
    await page.getByRole("button", { name: "Загрузить", exact: true }).click();
    const item = page.locator("article").filter({ hasText: name });
    await expect(item).toBeVisible();
    await expect(item.getByText(/В архив|Удалить/)).toHaveCount(0);
    await item.getByRole("button", { name: "Скрыть" }).click();
    await expect(item).toHaveCount(0);
    await page.getByText("Скрытые", { exact: true }).click();
    await expect(page).toHaveURL(/status=hidden/);
    await page.reload();
    await item.getByRole("button", { name: "Активировать" }).click();
    await expect(item).toHaveCount(0);
    await page.getByText("Активные", { exact: true }).click();
    await expect(item).toBeVisible();
    await item.getByRole("button", { name: "Скрыть" }).click();
    await expect(item).toHaveCount(0);
  });

  test("a batch can start hidden and retain its restricted tag", async ({ page }) => {
    await signIn(page, "/admin/memes");
    await page.setViewportSize({ width: 390, height: 850 });
    await page.getByRole("button", { name: "Добавить мем" }).click();
    const dialog = page.getByRole("dialog");
    const field = dialog.getByLabel("Название", { exact: true });
    const files = [];
    for (const id of [1, 2]) {
      await field.fill("Batch " + Date.now() + " " + id);
      files.push({ name: "local" + id + ".png", mimeType: "image/png", buffer: await dialog.screenshot() });
    }
    await dialog.locator('input[type="file"]').setInputFiles(files);
    await dialog.getByText("Скрыт", { exact: true }).click();
    await dialog.getByRole("combobox", { name: "Теги" }).click();
    await page.getByText("NSFW", { exact: true }).last().click();
    await dialog.getByText("Теги для всех файлов").click();
    await dialog.getByRole("button", { name: "Загрузить", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page).toHaveURL(/status=hidden/);
    for (const i of [0, 1]) {
      const meme = page.locator("article").nth(i);
      await expect(meme.getByText("nsfw", { exact: true })).toBeVisible();
      await expect(meme.getByText("Скрыт", { exact: true })).toBeVisible();
    }
    await page.getByRole("button", { name: "Открыть меню" }).click();
    await page.getByRole("button", { name: /Выйти/ }).click();
    await expect(page.getByLabel("Логин")).toBeVisible();
    await page.reload();
    await expect(page.getByLabel("Логин")).toBeVisible();
  });
});
