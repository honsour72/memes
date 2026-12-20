import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { MatchStatePlayer, MatchStateRound } from "../../api/types";
import { SharedTable } from "./SharedTable";

const players: MatchStatePlayer[] = [
  { id: "alice", displayName: "Alice", joinOrder: 1, score: 0, isActive: true },
  { id: "bob", displayName: "Bob", joinOrder: 2, score: 0, isActive: true },
];

const submissionRound: MatchStateRound = {
  id: "round-1",
  roundIndex: 1,
  leaderPlayerId: "bob",
  situationText: "Когда тесты зелёные с первого раза",
  status: "waiting_for_submissions",
  submittedPlayerIds: ["alice"],
  submittedCount: 1,
  playerCount: 1,
  hasSubmitted: false,
  canVote: false,
  canLeaderPick: false,
  submissions: [
    {
      id: "submission-1",
      playerId: "alice",
      playerName: "Alice",
      meme: { id: "meme-1", title: "Мем Alice", imageUrl: "/static/meme-1.webp" },
    },
  ],
};

describe("SharedTable", () => {
  it("shows submitted memes without identifying authors on the shared table", () => {
    render(<SharedTable round={submissionRound} players={players} />);

    expect(screen.getByRole("img", { name: "Мем 1" })).toBeTruthy();
    expect(screen.queryByAltText("Мем Alice")).toBeNull();
    expect(screen.queryByText("Alice")).toBeNull();
    expect(screen.getByRole("button", { name: "Мем 1" })).toBeTruthy();
    expect(screen.getByText("Мемы на столе: 1 из 1")).toBeTruthy();
  });

  it("does not select a disabled submission", () => {
    const onSelectSubmission = vi.fn();
    render(
      <SharedTable
        round={submissionRound}
        players={players}
        onSelectSubmission={onSelectSubmission}
        isSubmissionDisabled={() => true}
      />,
    );

    const card = screen.getByRole("button", { name: "Мем 1" });
    fireEvent.click(card);
    expect(onSelectSubmission).not.toHaveBeenCalled();
    expect(card.getAttribute("aria-disabled")).toBe("true");
  });
});
