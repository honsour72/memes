import { useEffect, useRef } from "react";
import type { MatchStatePlayer } from "../../api/types";

export type GameDrawerProps = {
  open: boolean;
  onClose: () => void;
  players: MatchStatePlayer[];
  viewerPlayerId: string | null;
  hostPlayerId?: string;
  leaderPlayerId?: string;
  submittedCount?: number;
  playerCount?: number;
  onLeave?: () => void;
  leaving?: boolean;
  canSkip?: boolean;
  onSkip?: () => void;
  skipping?: boolean;
  onKickPlayer?: (player: MatchStatePlayer) => void;
  busyPlayerId?: string | null;
};

const skipConfirmation = "Пропустить раунд? Победителя и очков в этом раунде не будет";

export const GameDrawer = ({
  open,
  onClose,
  players,
  viewerPlayerId,
  hostPlayerId,
  leaderPlayerId,
  submittedCount,
  playerCount,
  onLeave,
  leaving = false,
  canSkip = false,
  onSkip,
  skipping = false,
  onKickPlayer,
  busyPlayerId = null,
}: GameDrawerProps) => {
  const closeButtonRef = useRef<HTMLButtonElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const isHost = viewerPlayerId === hostPlayerId;

  useEffect(() => {
    if (!open) return;
    previousFocusRef.current = document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
    closeButtonRef.current?.focus();

    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      previousFocusRef.current?.focus();
    };
  }, [onClose, open]);

  if (!open) return null;

  return (
    <div
      className="game-drawer-backdrop"
      onMouseDown={(event) => {
        if (event.currentTarget === event.target) onClose();
      }}
    >
      <dialog open className="game-drawer" aria-labelledby="game-menu-title" aria-modal="true">
        <div className="game-drawer-heading">
          <div>
            <p className="play-kicker">Комната</p>
            <h2 id="game-menu-title">Игра</h2>
          </div>
          <button ref={closeButtonRef} type="button" className="btn-icon" onClick={onClose} aria-label="Закрыть меню">
            ×
          </button>
        </div>

        {typeof submittedCount === "number" && typeof playerCount === "number" && (
          <p className="game-drawer-progress">Мемы на столе: {submittedCount} из {playerCount}</p>
        )}

        <ol className="game-score-list" aria-label="Счёт игроков">
          {[...players]
            .sort((left, right) => right.score - left.score || left.joinOrder - right.joinOrder)
            .map((player) => (
              <li key={player.id} className="game-score-row">
                <span>
                  <strong>{player.displayName}</strong>
                  {player.id === viewerPlayerId && <span className="game-role-label">вы</span>}
                  {player.id === hostPlayerId && <span className="game-role-label">организатор</span>}
                  {player.id === leaderPlayerId && <span className="game-role-label">ведущий</span>}
                </span>
                <span className="score-badge">{player.score}</span>
                {isHost && player.id !== viewerPlayerId && player.isActive && onKickPlayer && (
                  <button
                    type="button"
                    className="btn-ghost"
                    disabled={busyPlayerId === player.id}
                    onClick={() => onKickPlayer(player)}
                  >
                    Убрать
                  </button>
                )}
              </li>
            ))}
        </ol>

        <div className="game-drawer-actions">
          {canSkip && onSkip && (
            <button
              type="button"
              className="btn-secondary"
              disabled={skipping}
              onClick={() => {
                if (window.confirm(skipConfirmation)) onSkip();
              }}
            >
              {skipping ? "Пропускаем…" : "Пропустить раунд"}
            </button>
          )}
          {onLeave && (
            <button type="button" className="btn-ghost" disabled={leaving} onClick={onLeave}>
              {leaving ? "Выходим…" : "Выйти из игры"}
            </button>
          )}
        </div>
      </dialog>
    </div>
  );
};
