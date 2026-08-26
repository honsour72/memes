import React, { useEffect, useRef, useState } from "react";
import { useParams, Link } from "react-router-dom";
import { QRCodeSVG } from "qrcode.react";
import { useMatchState } from "../../hooks/useMatchState";
import * as api from "../../api/client";
import { getPublicOrigin } from "../../api/client";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { ThemeToggleButton } from "../components/UtilityButtons";
import { ResultsPodium } from "../components/ResultsPodium";
import type { MatchStateLastRound, RoundHistoryItem } from "../../api/types";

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

export const TableViewPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
	const { state, loading, error, connectionStatus } = useMatchState(code, { useWs: true, tableView: true });

  const [winnerBanner, setWinnerBanner] = useState<MatchStateLastRound | null>(null);
  const [roundHistory, setRoundHistory] = useState<RoundHistoryItem[]>([]);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const prevRoundIndexRef = useRef<number>(0);
  const bannerTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    const roundIdx = state?.currentRound?.roundIndex ?? 0;
    const lastRound = state?.lastRound;
    if (
      roundIdx > prevRoundIndexRef.current &&
      lastRound &&
      lastRound.roundIndex === roundIdx - 1 &&
      lastRound.winnerNames.length > 0
    ) {
      setWinnerBanner(lastRound);
      if (bannerTimerRef.current) clearTimeout(bannerTimerRef.current);
      bannerTimerRef.current = setTimeout(() => setWinnerBanner(null), 8000);
    }
    prevRoundIndexRef.current = roundIdx;
  }, [state?.currentRound?.roundIndex, state?.lastRound]);

  useEffect(() => {
    if (!code || state?.match?.status !== "completed") return;
    api
      .getRoundHistory(code)
      .then((rounds) => {
        setRoundHistory(rounds);
        setHistoryError(null);
      })
      .catch((e) => setHistoryError(e?.message ?? "Не удалось загрузить ситуации"));
  }, [code, state?.match?.status]);

  if (!code) return null;
  if (loading && !state) {
    return (
      <div className="app-shell">
        <main className="app-main"><p className="muted">Загрузка…</p></main>
      </div>
    );
  }
  if (error) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <p style={{ color: "#f97373" }}>{error}</p>
          <Link to="/" className="btn-secondary">На главную</Link>
        </main>
      </div>
    );
  }

  const round = state?.currentRound;
  const players = state?.players ?? [];
  const activePlayers = players.filter((player) => player.isActive);
  const submissions = round?.submissions ?? [];
  const match = state?.match;
  const leaderName = players.find((p) => p.id === round?.leaderPlayerId)?.displayName ?? "Ведущий";
  const sortedPlayers = [...players].sort((a, b) => b.score - a.score);

  return (
    <div className="app-shell" style={{ minHeight: "100vh" }}>
      <ConnectionIndicator status={connectionStatus} />
      {winnerBanner && (
        <div className="winner-banner">
          <div>
            <div style={{ fontWeight: 700, fontSize: "1.25rem" }}>
              Победитель раунда {winnerBanner.roundIndex}: {winnerBanner.winnerNames.join(", ")}
            </div>
            <div style={{ fontSize: "0.9rem", opacity: 0.88, marginTop: "0.2rem" }}>
              "{winnerBanner.situationText}"
            </div>
          </div>
          <button onClick={() => setWinnerBanner(null)} className="btn-ghost">
            Закрыть
          </button>
        </div>
      )}

      <main
        className="app-main table-main"
        style={{
          width: "100%",
          padding: "clamp(0.75rem, 2vw, 2rem)",
          paddingTop: winnerBanner ? "6rem" : "clamp(0.75rem, 2vw, 2rem)",
        }}
      >
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title" style={{ fontSize: "1.5rem" }}>
                {match?.status === "completed"
                  ? "Игра завершена"
                  : round
                    ? `Раунд ${round.roundIndex}`
                    : "Ждём старт"}
              </h2>
              {round?.situationText && match?.status !== "completed" && (
                <p className="table-situation">
                  {round.situationText}
                </p>
              )}
            </div>
            <div className="card-actions">
              <span className="muted" style={{ fontSize: "0.9rem" }}>{code}</span>
              <Link to="/" className="btn-secondary">На главную</Link>
              <ThemeToggleButton />
            </div>
          </header>

          {match?.status === "completed" && (
            <>
              <p className="field-label" style={{ marginTop: "1rem" }}>Финальный счёт</p>
              <ResultsPodium players={sortedPlayers} />

              <Link to="/create" className="btn" style={{ marginTop: "0.75rem" }}>
                Новая игра
              </Link>

              <section className="results-drawer" aria-label="Ситуации игры">
                <h3 className="results-drawer-title">Ситуации</h3>
                {historyError && <p className="field-help" style={{ color: "#f97373" }}>{historyError}</p>}
                {roundHistory.length === 0 && !historyError && (
                  <p className="muted">Пока нет завершённых ситуаций.</p>
                )}
                {roundHistory.map((historyRound) => (
                  <details key={historyRound.roundIndex} className="round-details">
                    <summary>
                      <span>Раунд {historyRound.roundIndex}</span>
                      <strong>{historyRound.situationText}</strong>
                    </summary>
                    <div className="round-meme-strip">
                      {historyRound.submissions.length === 0 && <p className="muted">Мемы не отправляли.</p>}
                      {historyRound.submissions.map((sub) => (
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
            </>
          )}

          {match?.status === "waiting_for_players" && (
            <div className="table-join-layout">
              <div style={{ flex: "1 1 320px", minWidth: 0 }}>
                <p className="muted">
                  {activePlayers.length >= match.maxPlayers
                    ? "Ждем пока один из игроков нажмёт 'Начать игру'"
                    : `Ждём игроков… (${activePlayers.length} / ${match.maxPlayers})`}
                </p>
                <div style={{ display: "flex", flexWrap: "wrap", gap: "0.5rem", marginTop: "0.75rem" }}>
                  {activePlayers.map((p) => (
                    <span key={p.id} className="pill" style={{ fontSize: "1rem" }}>{p.displayName}</span>
                  ))}
                </div>
              </div>
              <div className="qr-card qr-card-large">
                <QRCodeSVG value={`${getPublicOrigin()}/match/${code}`} size={220} level="M" includeMargin />
              </div>
            </div>
          )}

          {match?.status === "in_progress" && round && (
            <>
              <p className="muted" style={{ marginTop: "0.25rem" }}>
                Ведущий: <strong>{leaderName}</strong>
              </p>

              {round.status === "waiting_for_submissions" && (
                <div style={{ marginTop: "1.25rem" }}>
                  <p className="field-label">Мемы: {round.submittedCount} / {round.playerCount}</p>
                  <div style={{ display: "flex", flexWrap: "wrap", gap: "0.5rem", marginTop: "0.4rem" }}>
                    {activePlayers
                      .filter((p) => p.id !== round.leaderPlayerId)
                      .map((p) => {
                        const submitted = round.submittedPlayerIds?.includes(p.id);
                        return (
                          <span
                            key={p.id}
                            className="pill"
                            style={{
                              opacity: submitted ? 1 : 0.5,
                              background: submitted ? "var(--accent)" : undefined,
                              color: submitted ? "var(--accent-contrast)" : undefined,
                              fontSize: "0.9rem",
                            }}
                          >
                            {submitted ? "✓ " : "○ "}
                            {p.displayName}
                          </span>
                        );
                      })}
                  </div>
                  <p className="muted" style={{ marginTop: "1rem" }}>
                    Ждём, пока все выберут мем.
                  </p>
                </div>
              )}

              {round.status === "waiting_for_decision" && submissions.length > 0 && (
                <div className="table-decision">
                  <p className="field-label">Мемы этого раунда</p>
                  <div className="submission-grid table-submission-grid">
                    {submissions.map((sub) => (
                      <div key={sub.id} className="meme-choice" style={{ cursor: "default" }}>
                        <img
                          className="table-submission-image"
                          src={resolveUrl(sub.meme.imageUrl)}
                          alt=""
                        />
                        {sub.playerName && <div className="meme-choice-title">{sub.playerName}</div>}
                      </div>
                    ))}
                  </div>
                  <p className="muted" style={{ marginTop: "1rem" }}>
                    {match.winnerMode === "vote_only"
                      ? "Игроки голосуют…"
                      : `${leaderName} выбирает победителя…`}
                  </p>
                </div>
              )}

              <div style={{ marginTop: "2rem", paddingTop: "1rem", borderTop: "1px solid var(--border-subtle)" }}>
                <p className="field-label" style={{ marginBottom: "0.5rem" }}>Счёт</p>
                <div style={{ display: "flex", flexWrap: "wrap", gap: "0.5rem" }}>
                  {[...players]
                    .sort((a, b) => b.score - a.score)
                    .map((p) => (
                      <span key={p.id} className="pill" style={{ fontSize: "1rem", opacity: p.isActive ? 1 : 0.55 }}>
                        {p.displayName}: {p.score}
                      </span>
                    ))}
                </div>
              </div>
            </>
          )}
        </section>
      </main>
    </div>
  );
};
