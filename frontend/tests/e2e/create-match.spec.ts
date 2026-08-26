import { expect, test } from "playwright/test";

test("creates an authenticated host session through the deployed frontend", async ({ page }) => {
  const apiRequests: Array<{ method: string; url: string; status: number; headers: Record<string, string> }> = [];
  page.on("response", (response) => {
    const url = response.url();
    if (url.includes("/api/")) {
      apiRequests.push({
        method: response.request().method(),
        url,
        status: response.status(),
        headers: response.request().headers(),
      });
    }
  });

  await page.goto("/create");
  await page.getByLabel("Имя организатора").fill("Host");
  await page.getByRole("button", { name: "Создать игру" }).click();

  await expect(page).toHaveURL(/\/match\/[A-Z2-7]+\/lobby$/);
  await expect(page.getByRole("heading", { name: "Лобби" })).toBeVisible();
  await expect(page.getByText("Host", { exact: true })).toBeVisible();
  await expect(page.getByText("Приглашение", { exact: true })).toBeVisible();

  expect(apiRequests).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        method: "POST",
        status: 201,
        url: expect.stringContaining("/api/v1/matches"),
      }),
    ]),
  );
  expect(apiRequests.some((request) => request.url.includes("/api/matches"))).toBe(false);
  expect(
    apiRequests.some((request) => request.url.includes("/matches") && !request.url.includes("/api/v1/matches")),
  ).toBe(false);
  expect(apiRequests.some((request) => "x-player-id" in request.headers)).toBe(false);
});
