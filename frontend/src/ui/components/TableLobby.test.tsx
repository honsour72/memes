import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TableLobby } from "./TableLobby";

const players = [
  { id: "alice", displayName: "Alice", joinOrder: 1, score: 0, isActive: true },
  { id: "bob", displayName: "Bob", joinOrder: 2, score: 0, isActive: true },
];

describe("TableLobby", () => {
  it("shows the code, QR and players without player controls", () => {
    const { container } = render(
      <TableLobby
        code="ABCD"
        players={players}
        maxPlayers={4}
        inviteURL="https://memes.example/match/ABCD"
      />,
    );

    expect(screen.getByText("ABCD")).toBeTruthy();
    expect(screen.getByText("2 из 4 игроков")).toBeTruthy();
    expect(screen.getByText("Alice")).toBeTruthy();
    expect(screen.getByText("Bob")).toBeTruthy();
    expect(container.querySelector(".invite-qr svg")?.getAttribute("width")).toBe("200");
    expect(screen.queryByRole("button", { name: /начать игру/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /убрать/i })).toBeNull();
  });
});
