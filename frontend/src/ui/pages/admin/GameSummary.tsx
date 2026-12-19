import type { GameReport } from "../../../api/admin";
export function duration(n: number | null) {
  if (n == null) return "—";
  const seconds = Math.round(n);
  return [
    Math.floor(seconds / 60) ? Math.floor(seconds / 60) + " мин" : "",
    seconds % 60 || !seconds ? (seconds % 60) + " с" : "",
  ]
    .filter(Boolean)
    .join(" ");
}
export const number = (n: number) => n.toLocaleString("ru-RU", { maximumFractionDigits: 1 });
export function GameSummary({ data }: { data: GameReport }) {
  return (
    <div className="am-panel am-report">
      <dl className="am-metrics">
        {[
          ["Завершено игр", data.completed],
          ["Игроков за игру", data.completed ? number(data.avgPlayers) : "—"],
          ["Среднее время", data.completed ? duration(data.avgSeconds) : "—"],
          ["Раундов за игру", data.completed ? number(data.avgRounds) : "—"],
        ].map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <div className="am-live">
        <span>Сейчас</span>
        <strong>Лобби · {data.waiting}</strong>
        <strong>Идут · {data.inProgress}</strong>
      </div>
    </div>
  );
}
