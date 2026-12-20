import { devices, expect, test, type Page } from "playwright/test";
import {
  closeExtraContexts,
  createRoom,
  currentLeader,
  joinRoom,
  openPublicTable,
  submitForNonLeaders,
  submissionCard,
  waitForRound,
  type PlayerHandle,
} from "./helpers";

async function createFourPlayerGame(
  browser: Parameters<typeof joinRoom>[0],
  hostPage: Page,
  baseURL: string,
  winnerMode: "leader_only" | "vote_only",
) {
  const room = await createRoom(hostPage, winnerMode);
  const alice = await joinRoom(browser, baseURL, room.code, "Alice", devices["Pixel 7"]);
  const bob = await joinRoom(browser, baseURL, room.code, "Bob", devices["iPad Mini"]);
  const cara = await joinRoom(browser, baseURL, room.code, "Cara", devices["Pixel 5"]);
  const players = [room.host, alice, bob, cara];
  const table = await openPublicTable(browser, baseURL, room.code, devices["Desktop Chrome"]);

  for (const player of players) {
    for (const expected of players) {
      await expect(player.page.getByText(expected.name, { exact: true })).toBeVisible();
    }
  }
  await expect(table.page.getByText("4 из 4 игроков", { exact: true })).toBeVisible();
  await expect(table.page.getByText("Host", { exact: true })).toBeVisible();
  await expect(table.page.getByText("Alice", { exact: true })).toBeVisible();
  await expect(table.page.getByText("Bob", { exact: true })).toBeVisible();
  await expect(table.page.getByText("Cara", { exact: true })).toBeVisible();

  await room.host.page.getByRole("button", { name: "Начать игру" }).click();
  await Promise.all(players.map(({ page }) => expect(page).toHaveURL(new RegExp(`/match/${room.code}/play$`))));
  for (const screen of [hostPage, alice.page, table.page]) {
    await expect(screen.getByRole("heading", { level: 1 })).toHaveCSS("white-space", "pre-line");
  }

  return { code: room.code, players, table };
}

test.describe("multiplayer game", () => {
  test.setTimeout(120_000);

  test("leader_only completes five live multiplayer rounds", async ({ browser, page, baseURL }) => {
    const game = await createFourPlayerGame(browser, page, baseURL!, "leader_only");
    try {
      for (let roundIndex = 1; roundIndex <= 5; roundIndex += 1) {
        await waitForRound(game.players, roundIndex);
        const leader = await currentLeader(game.players);
        const eligible = await submitForNonLeaders(game.players, leader, game.table.page);

        await expect(leader.page.getByRole("button", { name: "Выбрать победителя" })).toHaveCount(0);
        await submissionCard(leader.page, eligible[0]).click();
        await expect(leader.page.getByRole("button", { name: "Выбрать победителя" })).toBeVisible();
        await leader.page.getByRole("button", { name: "Выбрать победителя" }).click();

        if (roundIndex < 5) {
          await waitForRound(game.players, roundIndex + 1);
        }
      }

      await Promise.all(game.players.map(({ page: playerPage }) => (
        expect(playerPage).toHaveURL(new RegExp(`/match/${game.code}/results$`))
      )));
      await expect(game.table.page.getByRole("heading", { name: "Итоги игры" })).toBeVisible();
      await expect(game.table.page.getByRole("heading", { name: "Host" })).toBeVisible();
      await expect(game.table.page.getByRole("article", { name: /^Раунд / })).toHaveCount(5);
      for (const screen of [page, game.table.page]) {
        const scores = screen.getByRole("list", { name: "Счёт игроков" });
        await expect(scores.getByRole("listitem")).toHaveCount(game.players.length);
        await expect(scores).not.toContainText("#");
        await expect(screen.locator(".round-history-card header p").first()).toHaveCSS("white-space", "pre-line");
      }
      await page.getByRole("button", { name: "Оценить ситуации" }).click();
      await expect(page.locator(".situation-rating-row > span").first()).toHaveCSS("white-space", "pre-line");
      await expect(game.table.page.getByRole("link", { name: "Новая игра" })).toBeVisible();
    } finally {
      await closeExtraContexts(game.players, game.table.context);
    }
  });

  test("vote_only records one vote per eligible player in every round", async ({ browser, page, baseURL }) => {
    const game = await createFourPlayerGame(browser, page, baseURL!, "vote_only");
    const scores = new Map(game.players.map((player) => [player.name, 0]));
    try {
      for (let roundIndex = 1; roundIndex <= 5; roundIndex += 1) {
        await waitForRound(game.players, roundIndex);
        const leader = await currentLeader(game.players);
        const eligible = await submitForNonLeaders(game.players, leader, game.table.page);

        await expect(leader.page.getByRole("button", { name: /^Мем / }).first()).toHaveAttribute("aria-disabled", "true");
        const voteTargets = [eligible[1], eligible[0], eligible[0]];
        for (const [index, voter] of eligible.entries()) {
          await expect(submissionCard(voter.page, voter)).toHaveAttribute("aria-disabled", "true");
          await submissionCard(voter.page, voteTargets[index]).click();
          await voter.page.getByRole("button", { name: "Проголосовать" }).click();
          if (index < eligible.length - 1) {
            await expect(voter.page.getByText("Голос учтён. Ждём остальных.")).toBeVisible();
          }
        }
        scores.set(eligible[0].name, (scores.get(eligible[0].name) ?? 0) + 1);

        if (roundIndex < 5) {
          await waitForRound(game.players, roundIndex + 1);
          const observer = game.players[0];
          await observer.page.getByRole("button", { name: "Игра и счёт" }).click();
          const scoreList = observer.page.getByRole("list", { name: "Счёт игроков" });
          for (const player of game.players) {
            await expect(scoreList.getByRole("listitem").filter({ hasText: player.name })).toContainText(String(scores.get(player.name)));
          }
          await observer.page.getByRole("button", { name: "Закрыть меню" }).click();
          await expect(observer.page.getByRole("dialog")).toBeHidden();
        }
      }

      await expect(game.table.page.getByRole("heading", { name: "Итоги игры" })).toBeVisible();
      await expect(game.table.page.getByRole("heading", { name: "Host" })).toBeVisible();
      await expect(game.table.page.getByRole("article", { name: /^Раунд / })).toHaveCount(5);
      await expect(game.table.page.getByRole("link", { name: "Новая игра" })).toBeVisible();
    } finally {
      await closeExtraContexts(game.players, game.table.context);
    }
  });
});
