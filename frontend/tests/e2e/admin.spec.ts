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
    await item.getByRole("checkbox").check();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await item.getByRole("checkbox").uncheck();
    await item.getByText(name, { exact: true }).click();
    await expect(page.getByRole("dialog").getByLabel("Название", { exact: true })).toHaveValue(name);
    await page.getByRole("button", { name: "Отмена" }).click();
    await item.getByRole("button", { name: "Скрыть" }).click();
    await expect(item).toHaveCount(0);
    await expect(page.getByRole("dialog")).toHaveCount(0);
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

  test("situations default to active, TXT drafts stay hidden and clicks respect controls", async ({ page }) => {
    await signIn(page, "/admin/situations?status=hidden&q=missing");
    const name = "Ситуация " + Date.now();
    const add = page.getByRole("button", { name: "Добавить ситуацию" });
    const dialog = page.getByRole("dialog");
    const save = dialog.getByRole("button", { name: "Сохранить" });
    await add.click();
    await dialog.getByLabel("Текст ситуации").fill(name);
    await save.click();
    await expect(page).toHaveURL(/situations\?status=active$/);
    const row = page.getByRole("row").filter({ hasText: name });
    await expect(row.getByText("Активна")).toBeVisible();
    await row.getByRole("checkbox").check();
    await expect(dialog).toHaveCount(0);
    await row.getByRole("checkbox").uncheck();
    await row.getByText(name).click();
    await dialog.getByLabel("Текст ситуации").fill(name + "!");
    await save.click();
    await expect(row.getByText(name + "!")).toBeVisible();
    await row.getByRole("button", { name: "Скрыть" }).click();
    await expect(row).toHaveCount(0);
    await expect(dialog).toHaveCount(0);
    await page.setViewportSize({ width: 390, height: 850 });
    await add.click();
    const lines = ["A " + name, "B " + name];
    await dialog.locator('input[type="file"]').setInputFiles({
      name: "situations.txt", mimeType: "text/plain", buffer: Buffer.from(lines.join("\r\n\r\n")),
    });
    await expect(dialog.getByLabel("Текст ситуации")).toHaveValue(lines.join("\n\n"));
    await dialog.getByText("Скрыта", { exact: true }).click();
    await save.click();
    await expect(page).toHaveURL(/situations\?status=hidden$/);
    for (const text of lines) {
      const card = page.getByRole("article").filter({ hasText: text });
      await expect(card.getByText("Скрыта")).toBeVisible();
      await card.getByText("Скрыта").click();
      await expect(dialog.getByLabel("Текст ситуации")).toHaveValue(text);
      await dialog.getByRole("button", { name: "Отмена" }).click();
    }
  });

  test("a partial batch retries only unsaved lines and keeps the selected tags", async ({ page }) => {
    await signIn(page, "/admin/situations");
    const lines = ["A", "B", "C"].map((letter) => letter + " партия " + Date.now());
    await page.getByRole("button", { name: "Добавить ситуацию" }).click();
    const dialog = page.getByRole("dialog");
    const text = dialog.getByLabel("Текст ситуации");
    await text.fill(lines.join("\n"));
    await dialog.getByRole("combobox", { name: "Теги" }).click();
    await page.getByText("NSFW", { exact: true }).last().click();
    await dialog.getByText("Статус и теги применятся ко всем ситуациям.").click();
    let failed = false;
    await page.route("**/api/v1/admin/situations", (route) => {
      if (!failed && route.request().method() === "POST" && route.request().postDataJSON().text === lines[1]) {
        failed = true;
        return route.fulfill({ status: 500, json: { error: "test failure" } });
      }
      return route.continue();
    });
    const save = dialog.getByRole("button", { name: "Сохранить" });
    await save.click();
    await expect(text).toHaveValue(lines.slice(1).join("\n"));
    await save.click();
    await expect(dialog).toHaveCount(0);
    for (const line of lines) {
      const row = page.getByRole("row").filter({ hasText: line });
      await expect(row).toHaveCount(1);
      await expect(row.getByText("Активна")).toBeVisible();
      await expect(row.getByText("nsfw", { exact: true })).toBeVisible();
    }
  });

  test("tag rows and cards edit, selection and archive controls stay independent", async ({ page }) => {
    await signIn(page, "/admin/tags");
    const dialog = page.getByRole("dialog");
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      const tag = page.getByRole(width === 390 ? "article" : "row").filter({ hasText: "NSFW" });
      await tag.getByRole("checkbox").check();
      await expect(dialog).toHaveCount(0);
      await tag.getByRole("checkbox").uncheck();
      await tag.getByRole("button", { name: "В архив" }).click();
      await expect(page.getByText("Перенести теги в архив?")).toBeVisible();
      await expect(dialog).toHaveCount(0);
      await page.getByRole("button", { name: "Отмена" }).click();
      await tag.getByText("nsfw", { exact: true }).click();
      await expect(dialog.getByLabel("Код", { exact: true })).toHaveValue("nsfw");
      await dialog.getByRole("button", { name: "Отмена" }).click();
      await expect(dialog).toHaveCount(0);
    }
  });

  test("only completed games open via the whole row or card", async ({ page, request }) => {
    const summary = page.waitForResponse((response) => response.url().endsWith("/api/v1/admin/summary"));
    await signIn(page, "/admin/games");
    const api = new URL((await summary).url());
    expect(api.hostname).toBe("127.0.0.1");
    const matches = api.origin + "/api/v1/matches";
    const created = await request.post(matches, {
      data: {
        displayName: "Host", maxPlayers: 2, cardHandSize: 3,
        limitType: "situations", situationLimit: 1, situationTagMode: "any",
      },
    });
    expect(created.ok()).toBe(true);
    const { match: { code }, playerToken } = await created.json();
    const url = matches + "/" + code;
    const headers = { Authorization: "Bearer " + playerToken };
    const list = "/admin/games?q=" + code;
    for (const status of ["Лобби", "Идёт", "Завершена"]) {
      if (status === "Идёт") {
        expect((await request.post(url + "/join", { data: { displayName: "Guest" } })).ok()).toBe(true);
        expect((await request.post(url + "/start", { headers })).ok()).toBe(true);
      }
      if (status === "Завершена") {
        expect((await request.post(url + "/rounds/current/skip", { headers })).ok()).toBe(true);
      }
      await page.goto(list);
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 900 });
        const game = page.getByRole(width === 390 ? "article" : "row").filter({ hasText: code });
        await expect(game.getByText(status, { exact: true })).toBeVisible();
        await game.getByText(code).click();
        if (status === "Завершена") {
          await expect(page).toHaveURL("/match/" + code + "/results");
          await expect(page.getByRole("heading", { name: "Итоги игры" })).toBeVisible();
          await page.goBack();
        }
        await expect(page).toHaveURL(list);
        await expect(game).toBeVisible();
      }
    }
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
    await page.locator("article").first().getByText("nsfw", { exact: true }).click();
    await expect(dialog.getByText("Редактировать мем")).toBeVisible();
    await dialog.getByRole("button", { name: "Отмена" }).click();
    await page.getByRole("button", { name: "Открыть меню" }).click();
    await page.getByRole("button", { name: /Выйти/ }).click();
    await expect(page.getByLabel("Логин")).toBeVisible();
    await page.reload();
    await expect(page.getByLabel("Логин")).toBeVisible();
  });
});
