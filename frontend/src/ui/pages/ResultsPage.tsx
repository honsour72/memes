import React from "react";
import { useParams, Link, useNavigate } from "react-router-dom";
import { useMatchState } from "../../hooks/useMatchState";
import { PlayerBadge } from "../components/PlayerBadge";
import { ThemeToggleButton } from "../components/UtilityButtons";
import { ResultsPodium } from "../components/ResultsPodium";
import * as api from "../../api/client";
import type { RoundHistoryItem } from "../../api/types";

function resolveUrl(url: string): string {
  if (!url) return "";
  if (url.startsWith("http://") || url.startsWith("https://") || url.startsWith("data:")) return url;
  if (url.startsWith("/")) {
    try {
      return new URL(url, api.getApiBaseUrl()).toString();
    } catch {
      return url;
    }
  }
  return url;
}

export const ResultsPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
	const navigate = useNavigate();
	const { state, loading, error, session, playerId, unauthorized } = useMatchState(code, { useWs: false });
  const [roundHistory, setRoundHistory] = React.useState<RoundHistoryItem[]>([]);
  const [historyError, setHistoryError] = React.useState<string | null>(null);
  const [ratingsOpen, setRatingsOpen] = React.useState(false);
  const [ratings, setRatings] = React.useState<Record<string, number>>({});
  const [ratingError, setRatingError] = React.useState<string | null>(null);

	React.useEffect(() => {
	  if (code && (!session || unauthorized)) {
		navigate(`/match/${code}`, { replace: true });
	  }
	}, [code, navigate, session, unauthorized]);

  React.useEffect(() => {
    if (!code) return;
    api
      .getRoundHistory(code)
      .then((rounds) => {
        setRoundHistory(rounds);
        setHistoryError(null);
      })
      .catch((e) => setHistoryError(e?.message ?? "Не удалось загрузить ситуации"));
  }, [code]);

  if (!code) return null;
  if (loading && !state) {
    return (
      <div className="app-shell">
        <main className="app-main"><p className="muted">Загрузка…</p></main>
      </div>
    );
  }
  if (error || !state) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <p className="muted" style={{ color: "#f97373" }}>{error || "Игра не найдена"}</p>
          <Link to="/" className="btn-secondary">На главную</Link>
        </main>
      </div>
    );
  }

  const players = [...(state.players ?? [])].sort((a, b) => b.score - a.score);
  const rate = async (situationId: string, rating: number) => {
	if (!session || !code) return;
    setRatings((prev) => ({ ...prev, [situationId]: rating }));
    setRatingError(null);
    try {
	  await api.rateSituation(code, session.token, situationId, rating);
    } catch (e: any) {
      setRatingError(e?.message ?? "Не удалось сохранить оценку");
    }
  };

  return (
    <div className="app-shell">
      <main className="app-main">
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title">Итоги игры</h2>
              <p className="card-subtitle">Матч {code}</p>
            </div>
            <div className="card-actions">
			  <PlayerBadge state={state} playerId={playerId} />
              <Link to="/" className="btn-ghost">← На главную</Link>
              <ThemeToggleButton />
            </div>
          </header>

          <p className="field-label">Финальный счёт</p>
          <ResultsPodium players={players} />

          <Link to="/create" className="btn" style={{ marginTop: "0.75rem" }}>
            Новая игра
          </Link>
          <button type="button" className="btn-secondary" style={{ marginTop: "0.75rem", marginLeft: "0.75rem" }} onClick={() => setRatingsOpen((open) => !open)}>
            Оценить ситуации
          </button>

          {ratingsOpen && (
            <section className="situation-rating-panel">
              <h3 className="results-drawer-title">Оценка ситуаций</h3>
              {ratingError && <p className="field-help" style={{ color: "#f97373" }}>{ratingError}</p>}
              {roundHistory.map((round) => (
                <div key={round.situationId} className="situation-rating-row">
                  <span>{round.situationText}</span>
                  <div className="star-rating" aria-label={`Оценка ситуации ${round.roundIndex}`}>
                    {[1, 2, 3, 4, 5].map((value) => (
                      <button
                        key={value}
                        type="button"
                        className={value <= (ratings[round.situationId] ?? 0) ? "star-rating-active" : ""}
                        onClick={() => rate(round.situationId, value)}
						disabled={!session}
                      >
                        ★
                      </button>
                    ))}
                  </div>
                </div>
              ))}
              {roundHistory.length === 0 && <p className="muted">Пока нечего оценивать.</p>}
            </section>
          )}

          <section className="results-drawer" aria-label="Ситуации игры">
            <h3 className="results-drawer-title">Ситуации</h3>
            {historyError && <p className="field-help" style={{ color: "#f97373" }}>{historyError}</p>}
            {roundHistory.length === 0 && !historyError && (
              <p className="muted">Пока нет завершённых ситуаций.</p>
            )}
            {roundHistory.map((round) => (
              <details key={round.roundIndex} className="round-details">
                <summary>
                  <span>Раунд {round.roundIndex}</span>
                  <strong>{round.situationText}</strong>
                </summary>
                <div className="round-meme-strip">
                  {round.submissions.length === 0 && <p className="muted">Мемы не отправляли.</p>}
                  {round.submissions.map((sub) => (
                    <figure key={sub.id} className={`round-meme ${sub.isWinner ? "round-meme-winner" : ""}`}>
                      <img src={resolveUrl(sub.meme.imageUrl)} alt={sub.meme.title ?? sub.playerName} />
                      <figcaption>
                        {sub.isWinner && <span className="winner-dot">Победитель</span>}
                        {sub.playerName}
                      </figcaption>
                    </figure>
                  ))}
                </div>
              </details>
            ))}
          </section>
        </section>
      </main>
    </div>
  );
};
