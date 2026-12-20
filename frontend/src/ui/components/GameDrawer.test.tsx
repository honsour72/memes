import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MatchStatePlayer } from "../../api/types";
import { GameDrawer } from "./GameDrawer";

const players: MatchStatePlayer[] = [
  { id: "host", displayName: "Alice", joinOrder: 1, score: 2, isActive: true },
  { id: "guest", displayName: "Bob", joinOrder: 2, score: 1, isActive: true },
];

describe("GameDrawer", () => {
  afterEach(() => vi.restoreAllMocks());

  it("closes on Escape and restores focus", async () => {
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
    const close = await screen.findByRole("button", { name: "Закрыть меню" });
    await waitFor(() => expect(document.activeElement).toBe(close));

    fireEvent.keyDown(close, { key: "Escape", keyCode: 27 });
    expect(onClose).toHaveBeenCalledOnce();

    rerender(
      <>
        <button type="button">Открыть меню</button>
        <GameDrawer open={false} onClose={onClose} players={players} viewerPlayerId="host" />
      </>,
    );
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  });

  it("confirms a scoreless skip and exposes organizer controls", async () => {
    const onSkip = vi.fn();
    const onKickPlayer = vi.fn();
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
    expect(
      await screen.findByText("Пропустить раунд? Победителя и очков в этом раунде не будет"),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Отмена" }));
    expect(onSkip).not.toHaveBeenCalled();

    fireEvent.click(screen.getAllByRole("button", { name: "Пропустить раунд" })[0]);
    fireEvent.click((await screen.findAllByRole("button", { name: "Пропустить раунд" }))[1]);
    expect(onSkip).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole("button", { name: "Убрать" }));
    expect(onKickPlayer).not.toHaveBeenCalled();
    fireEvent.click((await screen.findAllByRole("button", { name: "Убрать" }))[1]);
    expect(onKickPlayer).toHaveBeenCalledWith(players[1]);
  });
});
