import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MatchStatePlayer } from "../../api/types";
import { GameDrawer } from "./GameDrawer";

const players: MatchStatePlayer[] = [
  { id: "host", displayName: "Alice", joinOrder: 1, score: 2, isActive: true },
  { id: "guest", displayName: "Bob", joinOrder: 2, score: 1, isActive: true },
];

describe("GameDrawer", () => {
  afterEach(() => vi.restoreAllMocks());

  it("closes on Escape and restores focus", () => {
    const onClose = vi.fn();
    const { rerender } = render(
      <>
        <button type="button">Открыть меню</button>
        <GameDrawer open={false} onClose={onClose} players={players} viewerPlayerId="host" />
      </>,
    );
    const trigger = screen.getByRole("button", { name: "Открыть меню" });
    trigger.focus();

    rerender(
      <>
        <button type="button">Открыть меню</button>
        <GameDrawer open onClose={onClose} players={players} viewerPlayerId="host" />
      </>,
    );
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Закрыть меню" }));

    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).toHaveBeenCalledOnce();

    rerender(
      <>
        <button type="button">Открыть меню</button>
        <GameDrawer open={false} onClose={onClose} players={players} viewerPlayerId="host" />
      </>,
    );
    expect(document.activeElement).toBe(trigger);
  });

  it("confirms a scoreless skip and exposes organizer controls", () => {
    const onSkip = vi.fn();
    const onKickPlayer = vi.fn();
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    render(
      <GameDrawer
        open
        onClose={vi.fn()}
        players={players}
        viewerPlayerId="host"
        hostPlayerId="host"
        leaderPlayerId="guest"
        canSkip
        onSkip={onSkip}
        onKickPlayer={onKickPlayer}
      />,
    );

    expect(screen.getByText("организатор")).toBeTruthy();
    expect(screen.getByText("ведущий")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Пропустить раунд" }));
    expect(confirm).toHaveBeenCalledWith("Пропустить раунд? Победителя и очков в этом раунде не будет");
    expect(onSkip).not.toHaveBeenCalled();

    confirm.mockReturnValue(true);
    fireEvent.click(screen.getByRole("button", { name: "Пропустить раунд" }));
    expect(onSkip).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole("button", { name: "Убрать" }));
    expect(onKickPlayer).toHaveBeenCalledWith(players[1]);
  });
});
