import { expect, type Browser, type BrowserContext, type BrowserContextOptions, type Page } from "playwright/test";

export type PlayerHandle = {
  name: string;
  context: BrowserContext;
  page: Page;
  submittedMemeTitle?: string;
};

export type CreatedRoom = {
  code: string;
  host: PlayerHandle;
};

export async function createRoom(
  page: Page,
  winnerMode: "leader_only" | "vote_only",
  options: { playerCount?: number; situationCount?: number } = {},
): Promise<CreatedRoom> {
  const playerCount = options.playerCount ?? 4;
  const situationCount = options.situationCount ?? 5;
  const tagsLoaded = page.waitForResponse((response) => response.url().includes("/api/v1/tags"));
  await page.goto("/create");
  await tagsLoaded;

  await page.getByLabel("Имя организатора").fill("Host");
  await page.getByRole("spinbutton", { name: "Количество игроков", exact: true }).fill(String(playerCount));
  await page.getByText("Дополнительные настройки", { exact: true }).click();
  await page.getByRole("spinbutton", { name: "Количество ситуаций", exact: true }).fill(String(situationCount));
  if (winnerMode === "vote_only") {
    await page.getByRole("button", { name: "Только голосование" }).click();
  }

  await page.getByRole("button", { name: "Создать игру" }).click();
  await expect(page).toHaveURL(/\/match\/[A-Z2-7]+\/lobby$/);
  const code = new URL(page.url()).pathname.split("/")[2];
  if (!code) throw new Error("Room code is absent from the lobby URL");

  return {
    code,
    host: { name: "Host", context: page.context(), page },
  };
}

export async function joinRoom(
  browser: Browser,
  baseURL: string,
  code: string,
  name: string,
  device: BrowserContextOptions,
): Promise<PlayerHandle> {
  const context = await browser.newContext({ ...device, baseURL });
  const page = await context.newPage();
  await page.goto(`/match/${code}`);
  await page.getByLabel("Имя в игре").fill(name);
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/match/${code}/lobby$`));
  return { name, context, page };
}

export async function openPublicTable(
  browser: Browser,
  baseURL: string,
  code: string,
  device: BrowserContextOptions,
): Promise<{ context: BrowserContext; page: Page }> {
  const context = await browser.newContext({ ...device, baseURL });
  const page = await context.newPage();
  await page.goto(`/match/${code}/table`);
  await expect(page.getByText(code, { exact: true })).toBeVisible();
  return { context, page };
}

export async function currentLeader(players: PlayerHandle[]): Promise<PlayerHandle> {
  for (const player of players) {
    // The score drawer also lists the leader, including during its exit animation.
    const header = player.page.getByRole("banner");
    if (await header.getByText("ведущий", { exact: true }).isVisible()) return player;
  }
  throw new Error("Current leader was not found");
}

export async function waitForRound(players: PlayerHandle[], roundIndex: number): Promise<void> {
  await Promise.all(players.map(({ page }) => (
    expect(page.getByText(`Раунд ${roundIndex} из 5`, { exact: true })).toBeVisible()
  )));
}

export async function submitForNonLeaders(
  players: PlayerHandle[],
  leader: PlayerHandle,
  table: Page,
): Promise<PlayerHandle[]> {
  const eligible = players.filter((player) => player !== leader);

  for (const [index, player] of eligible.entries()) {
    const hand = player.page.getByRole("group", { name: "Моя рука" });
    await expect(hand).toBeVisible();
    player.submittedMemeTitle = (await hand.getByRole("button").first().getAttribute("aria-label"))!;
    await hand.getByRole("button").first().click();
    await player.page.getByRole("button", { name: "Отправить мем" }).click();

    await expect(player.page.getByRole("button", { name: "Общий стол" })).toHaveAttribute("aria-pressed", "true");
    await expect(submissionCard(table, player)).toBeVisible();
    await expect(table.getByRole("button", { name: /^Мем / })).toHaveCount(index + 1);

    await player.page.getByRole("button", { name: "Моя рука" }).click();
    await expect(player.page.getByRole("button", { name: "Отправить мем" })).toHaveCount(0);
    await expect(player.page.getByRole("group", { name: "Моя рука" }).getByRole("button")).toHaveCount(5);
    await expect(player.page.getByRole("group", { name: "Моя рука" }).getByRole("button").first()).toHaveAttribute("aria-disabled", "true");
    await player.page.getByRole("button", { name: "Общий стол" }).click();
  }

  return eligible;
}

export function submissionCard(page: Page, player: PlayerHandle) {
  if (!player.submittedMemeTitle) throw new Error(`${player.name} has not submitted a meme`);
  return page.getByRole("button").filter({ has: page.getByRole("img", { name: player.submittedMemeTitle, exact: true }) });
}

export async function closeExtraContexts(players: PlayerHandle[], tableContext: BrowserContext): Promise<void> {
  await Promise.all([
    ...players.slice(1).map((player) => player.context.close()),
    tableContext.close(),
  ]);
}
