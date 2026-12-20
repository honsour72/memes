import React from "react";
import type { MatchStatePlayer } from "../../api/types";

type ScoreGroup = {
  place: number;
  score: number;
  players: MatchStatePlayer[];
};

function groupByScore(standings: MatchStatePlayer[]): ScoreGroup[] {
  const groups: ScoreGroup[] = [];
  for (const [index, player] of standings.entries()) {
    const current = groups[groups.length - 1];
    if (current && current.score === player.score) {
      current.players.push(player);
      continue;
    }
    groups.push({ place: index + 1, score: player.score, players: [player] });
  }
  return groups;
}

export const ResultsPodium: React.FC<{ standings: MatchStatePlayer[] }> = ({ standings }) => {
  const groups = groupByScore(standings);
  const visualOrder = [2, 1, 3];

  return (
    <div className="results-podium-wrap">
      <div className="results-podium" aria-label="Пьедестал победителей">
        {visualOrder.map((place) => {
          const group = groups.find((item) => item.place === place);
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
        <p className="muted results-tie-note">При равном счёте игроки делят место.</p>
      )}

      <ul className="results-score-list" aria-label="Счёт игроков">
        {standings.map((player) => (
          <li key={player.id} className="results-row">
            <span>{player.displayName}</span>
            <span className="score-badge">{player.score}</span>
          </li>
        ))}
      </ul>
    </div>
  );
};
