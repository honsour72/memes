import React from "react";
import type { MatchStatePlayer } from "../../api/types";

type ScoreGroup = {
  place: number;
  score: number;
  players: MatchStatePlayer[];
};

function groupByScore(players: MatchStatePlayer[]): ScoreGroup[] {
  const sorted = [...players].sort((a, b) => b.score - a.score || a.joinOrder - b.joinOrder);
  const groups: ScoreGroup[] = [];
  for (const [index, player] of sorted.entries()) {
    const current = groups[groups.length - 1];
    if (current && current.score === player.score) {
      current.players.push(player);
      continue;
    }
    groups.push({ place: index + 1, score: player.score, players: [player] });
  }
  return groups;
}

export const ResultsPodium: React.FC<{ players: MatchStatePlayer[] }> = ({ players }) => {
  const groups = groupByScore(players);
  const podiumGroups = groups.filter((group) => group.place <= 3);
  const remainingGroups = groups.filter((group) => group.place > 3);
  const visualOrder = [2, 1, 3];

  return (
    <div className="results-podium-wrap">
      <div className="results-podium" aria-label="Пьедестал победителей">
        {visualOrder.map((place) => {
          const group = podiumGroups.find((item) => item.place === place);
          return (
            <div key={place} className={`podium-step podium-step-${place} ${group ? "" : "podium-step-empty"}`}>
              <div className="podium-players">
                {group?.players.map((player) => (
                  <strong key={player.id}>{player.displayName}</strong>
                ))}
              </div>
              <div className="podium-block">
                <span className="podium-place">{place}</span>
                {group && <span className="podium-score">{group.score}</span>}
              </div>
            </div>
          );
        })}
      </div>

      {groups.some((group) => group.players.length > 1) && (
        <p className="muted results-tie-note">При равном счёте игроки делят место. Следующее место учитывает всех игроков выше.</p>
      )}

      {remainingGroups.length > 0 && (
        <ol className="results-rest-list" aria-label="Остальные игроки">
          {remainingGroups.map((group) => (
            <li key={`${group.place}-${group.score}`} className="results-row">
              <span>
                #{group.place} {group.players.map((player) => player.displayName).join(", ")}
              </span>
              <span className="score-badge">{group.score}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
};
