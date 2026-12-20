import { useRef } from "react";
import { Button, Drawer, Progress, Tag } from "antd";
import { CloseOutlined } from "@ant-design/icons";
import { ConfirmAction } from "./GamePanels";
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
  const closeRef = useRef<HTMLButtonElement>(null);
  const isHost = viewerPlayerId === hostPlayerId;
  return (
    <Drawer
      title="Игра и счёт"
      width="min(100vw, 430px)"
      open={open}
      onClose={onClose}
      closable={false}
      afterOpenChange={(visible) => {
        if (visible) closeRef.current?.focus();
      }}
      destroyOnHidden
      extra={
        <Button
          ref={closeRef}
          type="text"
          aria-label="Закрыть меню"
          icon={<CloseOutlined />}
          onClick={onClose}
        />
      }
      footer={
        <div className="game-drawer-actions">
          {canSkip && onSkip && (
            <ConfirmAction
              label="Пропустить раунд"
              title={skipConfirmation}
              busy={skipping}
              onConfirm={onSkip}
            />
          )}
          {onLeave && (
            <ConfirmAction
              label="Выйти из игры"
              title="Точно выйти из игры?"
              danger
              busy={leaving}
              onConfirm={onLeave}
            />
          )}
        </div>
      }
    >
      {typeof submittedCount === "number" && typeof playerCount === "number" && (
        <div className="game-drawer-progress">
          Мемы на столе: {submittedCount} из {playerCount}
          <Progress percent={(100 * submittedCount) / Math.max(1, playerCount)} showInfo={false} />
        </div>
      )}
      <ol className="game-score-list" aria-label="Счёт игроков">
        {[...players]
          .sort((a, b) => b.score - a.score || a.joinOrder - b.joinOrder)
          .map((player) => (
            <li key={player.id} className="game-score-row">
              <div>
                <strong>{player.displayName}</strong>
                <div className="game-roles">
                  {player.id === viewerPlayerId && <Tag bordered={false}>вы</Tag>}
                  {player.id === hostPlayerId && <Tag bordered={false}>организатор</Tag>}
                  {player.id === leaderPlayerId && <Tag bordered={false}>ведущий</Tag>}
                </div>
              </div>
              {isHost && player.id !== viewerPlayerId && player.isActive && onKickPlayer && (
                <ConfirmAction
                  label="Убрать"
                  title={`Убрать игрока ${player.displayName}?`}
                  busy={busyPlayerId === player.id}
                  danger
                  onConfirm={() => onKickPlayer(player)}
                />
              )}
              <span className="score-badge">{player.score}</span>
            </li>
          ))}
      </ol>
    </Drawer>
  );
};
