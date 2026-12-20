import { render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import type { MatchStatePlayer, RoundHistoryItem } from "../../api/types";
import { GameResults } from "./GameResults";

const players: MatchStatePlayer[] = [
  { id: "alice", displayName: "Alice", joinOrder: 1, score: 3, isActive: true },
  { id: "bob", displayName: "Bob", joinOrder: 2, score: 3, isActive: true },
  { id: "carol", displayName: "Carol", joinOrder: 3, score: 1, isActive: true },
];

const completedRound: RoundHistoryItem = {
  roundIndex: 1,
  situationId: "situation-1",
  situationText: "Когда тест наконец прошёл",
  isSkipped: false,
  submissions: [
    {
      id: "submission-alice",
      playerId: "alice",
      playerName: "Alice",
      meme: { id: "meme-1", title: "Мем Alice", imageUrl: "/static/meme-1.webp" },
      isWinner: true,
    },
  ],
};

const skippedRound: RoundHistoryItem = {
  roundIndex: 2,
  situationId: "situation-2",
  situationText: "Когда все отошли за пиццей",
  isSkipped: true,
  submissions: [
    {
      id: "submission-bob",
      playerId: "bob",
      playerName: "Bob",
      meme: { id: "meme-2", title: "Мем Bob", imageUrl: "/static/meme-2.webp" },
      isWinner: false,
    },
  ],
};

describe("GameResults", () => {
  it("keeps every player visible after a three-way tie for second place", () => {
    const matchPlayers: MatchStatePlayer[] = [
      { id: "misha", displayName: "Misha", joinOrder: 1, score: 3, isActive: true },
      { id: "second", displayName: "Second", joinOrder: 2, score: 3, isActive: true },
      { id: "emir", displayName: "Emir", joinOrder: 3, score: 5, isActive: true },
      { id: "masha", displayName: "mary_jane", joinOrder: 4, score: 1, isActive: true },
      { id: "third", displayName: "Third", joinOrder: 5, score: 3, isActive: true },
    ];
    render(<MemoryRouter><GameResults players={matchPlayers} rounds={[]} historyError={null} /></MemoryRouter>);

    const scores = screen.getByRole("list", { name: "Счёт игроков" });
    const rows = within(scores).getAllByRole("listitem");
    const expected = [["Emir", "5"], ["Misha", "3"], ["Second", "3"], ["Third", "3"], ["mary_jane", "1"]];
    expect(rows).toHaveLength(expected.length);
    expected.forEach(([name, score], index) => {
      expect(within(rows[index]).getByText(name)).toBeTruthy();
      expect(within(rows[index]).getByText(score)).toBeTruthy();
    });
    const podium = screen.getByLabelText("Пьедестал победителей");
    for (const name of ["Misha", "Second", "Emir", "Third"]) {
      expect(within(podium).getByText(name)).toBeTruthy();
    }
  });

  it("shows tied overall winners, standings and complete round history", () => {
    render(
      <MemoryRouter>
        <GameResults players={players} rounds={[completedRound, skippedRound]} historyError={null} />
      </MemoryRouter>,
    );

    expect(screen.getByRole("heading", { name: "Alice и Bob" })).toBeTruthy();
    expect(screen.getByText("3 очка")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Раунд 1" })).toBeTruthy();
    expect(screen.getByText("Когда тест наконец прошёл")).toBeTruthy();
    expect(screen.queryByAltText("Мем Alice")).toBeNull();
    expect(within(screen.getAllByRole("article")[0]).getByRole("img", { name: "Мем 1" })).toBeTruthy();
    expect(screen.getByText("Победитель")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Новая игра" }).getAttribute("href")).toBe("/create");
  });

  it("renders skipped history without a round winner and keeps submitted memes", () => {
    render(
      <MemoryRouter>
        <GameResults players={[]} rounds={[skippedRound]} historyError={null} />
      </MemoryRouter>,
    );

    const heading = screen.getByRole("heading", { name: "Раунд 2 — пропущен" });
    const round = heading.closest("article")!;
    expect(within(round).getByRole("img", { name: "Мем 1" })).toBeTruthy();
    expect(within(round).getByText("Bob")).toBeTruthy();
    expect(within(round).queryByText("Победитель")).toBeNull();
  });

  it("surfaces a history loading error without hiding final scores", () => {
    render(
      <MemoryRouter>
        <GameResults players={players} rounds={[]} historyError="История недоступна" />
      </MemoryRouter>,
    );

    expect(screen.getByText("История недоступна")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Alice и Bob" })).toBeTruthy();
  });
});
