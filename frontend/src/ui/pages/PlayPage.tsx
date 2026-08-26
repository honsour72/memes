import React, { useState, useRef, useEffect } from "react";
import { useParams, Link, useNavigate } from "react-router-dom";
import * as api from "../../api/client";
import { clearStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { PlayerBadge } from "../components/PlayerBadge";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { useIdleWarning, AFKWarningModal } from "../components/AFKWarningModal";
import { ThemeToggleButton } from "../components/UtilityButtons";
import type { MatchStateLastRound, MatchStateMeme } from "../../api/types";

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

interface WinnerBannerProps {
  data: MatchStateLastRound;
  onClose: () => void;
}

const WinnerBanner: React.FC<WinnerBannerProps> = ({ data, onClose }) => {
  const names = data.winnerNames.join(", ") || "Никто";
  return (
    <div className="winner-banner">
      <div>
        <div style={{ fontWeight: 700, fontSize: "1rem" }}>
          Победитель раунда {data.roundIndex}: {names}
        </div>
        <div style={{ fontSize: "0.82rem", opacity: 0.85, marginTop: "0.15rem" }}>
          "{data.situationText}"
        </div>
      </div>
      <button onClick={onClose} className="btn-ghost">
        Закрыть
      </button>
    </div>
  );
};

interface SubmissionProgressProps {
  submittedCount: number;
  playerCount: number;
  submittedPlayerIds: string[];
  players: Array<{ id: string; displayName: string; isActive: boolean }>;
  leaderId: string;
}

const SubmissionProgress: React.FC<SubmissionProgressProps> = ({
  submittedCount,
  playerCount,
  submittedPlayerIds,
  players,
  leaderId,
}) => {
  const submitted = new Set(submittedPlayerIds);
  return (
    <div style={{ marginTop: "1rem" }}>
      <p className="field-label" style={{ marginBottom: "0.4rem" }}>
        Мемы: {submittedCount} / {playerCount}
      </p>
      <div style={{ display: "flex", flexWrap: "wrap", gap: "0.4rem" }}>
        {players
          .filter((p) => p.id !== leaderId && p.isActive)
          .map((p) => (
            <span
              key={p.id}
              className="pill"
              style={{
                opacity: submitted.has(p.id) ? 1 : 0.55,
                background: submitted.has(p.id) ? "var(--accent)" : undefined,
                color: submitted.has(p.id) ? "var(--accent-contrast)" : undefined,
                fontSize: "0.82rem",
              }}
            >
              {submitted.has(p.id) ? "✓ " : "○ "}
              {p.displayName}
            </span>
          ))}
      </div>
    </div>
  );
};

type GalleryItem = {
  id: string;
  title?: string | null;
  subtitle?: string;
  imageUrl: string;
};

interface MemeGalleryProps {
  items: GalleryItem[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}

const MemeGallery: React.FC<MemeGalleryProps> = ({ items, selectedId, onSelect }) => {
  const [focusedIndex, setFocusedIndex] = useState(0);
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const touchStartXRef = useRef<number | null>(null);

  useEffect(() => {
    const selectedIndex = items.findIndex((item) => item.id === selectedId);
    setFocusedIndex((prev) => {
      if (selectedIndex >= 0) return selectedIndex;
      return Math.min(Math.max(prev, 0), Math.max(items.length - 1, 0));
    });
  }, [items, selectedId]);

  const focusIndex = (nextIndex: number) => {
    const clamped = Math.min(Math.max(nextIndex, 0), Math.max(items.length - 1, 0));
    setFocusedIndex(clamped);
    window.requestAnimationFrame(() => {
      itemRefs.current[clamped]?.scrollIntoView({
        behavior: "smooth",
        block: "nearest",
        inline: "center",
      });
    });
  };

  const handleTouchEnd = (event: React.TouchEvent<HTMLDivElement>) => {
    if (touchStartXRef.current === null) return;
    const endX = event.changedTouches[0]?.clientX ?? touchStartXRef.current;
    const deltaX = endX - touchStartXRef.current;
    touchStartXRef.current = null;
    if (Math.abs(deltaX) < 42) return;
    focusIndex(focusedIndex + (deltaX < 0 ? 1 : -1));
  };

  return (
    <div
      className="meme-gallery"
      aria-label="Галерея мемов"
      onTouchStart={(event) => {
        touchStartXRef.current = event.touches[0]?.clientX ?? null;
      }}
      onTouchEnd={handleTouchEnd}
    >
      {items.length > 1 && (
        <div className="meme-gallery-hint" aria-hidden="true">
          <span>‹</span>
          <span>листай</span>
          <span>›</span>
        </div>
      )}
      {items.map((item, index) => {
        const focused = index === focusedIndex;
        const selected = item.id === selectedId;
        return (
          <button
            key={item.id}
            ref={(node) => {
              itemRefs.current[index] = node;
            }}
            type="button"
            className={`meme-gallery-card ${focused ? "meme-gallery-card-focused" : ""} ${selected ? "meme-gallery-card-selected" : ""}`}
            onClick={() => {
              focusIndex(index);
              onSelect(item.id);
            }}
          >
            <img src={resolveUrl(item.imageUrl)} alt={item.title ?? item.subtitle ?? "Мем"} />
            {item.subtitle && (
              <span className="meme-gallery-caption">
                <span>{item.subtitle}</span>
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
};

function handToGalleryItems(hand: MatchStateMeme[]): GalleryItem[] {
  return hand.map((meme) => ({
    id: meme.id,
    title: meme.title,
    imageUrl: meme.imageUrl,
  }));
}

export const PlayPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
	const { state, loading, error, refresh, session, playerId, unauthorized, connectionStatus } = useMatchState(code, { useWs: true });

  const [submitting, setSubmitting] = useState(false);
  const [picking, setPicking] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [skipping, setSkipping] = useState(false);
  const [busyPlayerId, setBusyPlayerId] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [selectedMemeId, setSelectedMemeId] = useState<string | null>(null);
  const [selectedSubmissionId, setSelectedSubmissionId] = useState<string | null>(null);
  const [infoOpen, setInfoOpen] = useState(false);

  const [winnerBanner, setWinnerBanner] = useState<MatchStateLastRound | null>(null);
  const prevRoundIndexRef = useRef<number>(0);
  const bannerTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const { show: afkShow, countdown: afkCountdown, dismiss: afkDismiss } = useIdleWarning(
    !!state?.match && state.match.status === "in_progress",
  );

  useEffect(() => {
	if (code && (!session || unauthorized)) {
      navigate(`/match/${code}`, { replace: true });
    }
	}, [code, navigate, session, unauthorized]);

  useEffect(() => {
    const me = state?.players.find((player) => player.id === playerId);
    if (playerId && me && !me.isActive && code) {
	  clearStoredPlayerSession(code);
      navigate("/", { replace: true });
    }
  }, [code, navigate, playerId, state?.players]);

  useEffect(() => {
    if (state?.match?.status === "completed") {
      navigate(`/match/${code}/results`, { replace: true });
    }
  }, [state?.match?.status, code, navigate]);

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
      bannerTimerRef.current = setTimeout(() => setWinnerBanner(null), 6000);
    }
    prevRoundIndexRef.current = roundIdx;
  }, [state?.currentRound?.roundIndex, state?.lastRound]);

  useEffect(() => {
    setSelectedMemeId(null);
    setSelectedSubmissionId(null);
    setErr(null);
  }, [state?.currentRound?.id]);

  const handleSubmitMeme = async () => {
	if (!code || !session || !selectedMemeId) return;
    setErr(null);
    setSubmitting(true);
    try {
	  await api.submitMeme(code, session.token, selectedMemeId);
      refresh();
      setSelectedMemeId(null);
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось отправить мем");
    } finally {
      setSubmitting(false);
    }
  };

  const handleVote = async () => {
	if (!code || !session || !selectedSubmissionId) return;
    setErr(null);
    setPicking(true);
    try {
	  await api.vote(code, session.token, selectedSubmissionId);
      setSelectedSubmissionId(null);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось проголосовать");
    } finally {
      setPicking(false);
    }
  };

  const handleLeaderPick = async () => {
	if (!code || !session || !selectedSubmissionId) return;
    setErr(null);
    setPicking(true);
    try {
	  await api.leaderPick(code, session.token, [selectedSubmissionId]);
      setSelectedSubmissionId(null);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось выбрать победителя");
    } finally {
      setPicking(false);
    }
  };

  const handleSkipWaiting = async () => {
	if (!code || !session) return;
    setErr(null);
    setSkipping(true);
    try {
	  await api.skipRoundWait(code, session.token);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось перейти дальше");
    } finally {
      setSkipping(false);
    }
  };

  const handleLeave = async () => {
	if (!code || !session) return;
    if (!window.confirm("Точно выйти из игры?")) return;

    setErr(null);
    setLeaving(true);
    try {
	  await api.leaveMatch(code, session.token);
	  clearStoredPlayerSession(code);
      navigate("/", { replace: true });
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось выйти из игры");
    } finally {
      setLeaving(false);
    }
  };

  const handleKick = async (targetPlayerId: string, displayName: string) => {
	if (!code || !session) return;
    if (!window.confirm(`Убрать игрока ${displayName}?`)) return;

    setBusyPlayerId(targetPlayerId);
    setErr(null);
    try {
	  await api.kickPlayer(code, session.token, targetPlayerId);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось убрать игрока");
    } finally {
      setBusyPlayerId(null);
    }
  };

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
  const myHand = state?.myHand ?? [];
  const submissions = round?.submissions ?? [];
  const isLeader = round?.leaderPlayerId === playerId;
	const isHost = state?.match?.hostPlayerId === playerId;
  const status = round?.status ?? "";
  const winnerMode = state?.match?.winnerMode;
  const canSubmit = status === "waiting_for_submissions" && !isLeader && !round?.hasSubmitted;
  const canVote = !!(round?.canVote && status === "waiting_for_decision");
  const canLeaderPick = !!(round?.canLeaderPick && status === "waiting_for_decision");
  const waitingForOthers = status === "waiting_for_submissions" && !isLeader && round?.hasSubmitted;
  const leaderWaiting = status === "waiting_for_submissions" && isLeader;
  const nonLeaderWaiting = status === "waiting_for_decision" && !isLeader && !canVote;

  const allPlayers = state?.players ?? [];
  const activePlayers = allPlayers.filter((player) => player.isActive);
  const leaderName = allPlayers.find((p) => p.id === round?.leaderPlayerId)?.displayName ?? "Ведущий";
  const handItems = handToGalleryItems(myHand);
  const submissionItems = submissions.map((sub) => ({
    id: sub.id,
    title: sub.meme.title,
    subtitle: sub.playerName,
    imageUrl: sub.meme.imageUrl,
  }));
  const showHandGallery = canSubmit && handItems.length > 0;
  const showSubmissionGallery = (canLeaderPick || canVote) && submissionItems.length > 0;

  return (
    <div className="app-shell play-shell">
      <ConnectionIndicator status={connectionStatus} />
      {winnerBanner && (
        <WinnerBanner data={winnerBanner} onClose={() => setWinnerBanner(null)} />
      )}
      <AFKWarningModal show={afkShow} countdown={afkCountdown} onDismiss={afkDismiss} />

      <main className="play-layout" style={{ paddingTop: winnerBanner ? "5rem" : undefined }}>
        <section className="play-stage">
          <header className="play-stage-header">
            <div>
              <div className="play-kicker">Раунд</div>
              <h2 className="play-round-title">{round?.roundIndex ?? "–"}</h2>
            </div>
            <button
              type="button"
              className="btn-icon play-menu-button"
              aria-label="Открыть меню игры"
              onClick={() => setInfoOpen(true)}
            >
              ☰
            </button>
          </header>

          <p className="play-situation">
            {round?.situationText || "Ждём начало игры"}
          </p>

          {err && <p className="field-help play-error">{err}</p>}

          {leaderWaiting && round && (
            <div className="play-status-panel">
              <p>Вы ведущий. Игроки выбирают мемы.</p>
              <p className="muted">Ход остальных виден в меню игры.</p>
            </div>
          )}

          {showHandGallery && (
            <>
              <MemeGallery
                items={handItems}
                selectedId={selectedMemeId}
                onSelect={(id) => setSelectedMemeId(selectedMemeId === id ? null : id)}
              />
              {selectedMemeId && (
                <button
                  type="button"
                  className="btn play-primary-action"
                  disabled={submitting}
                  onClick={handleSubmitMeme}
                >
                  {submitting ? "Отправляем…" : "Отправить мем"}
                </button>
              )}
            </>
          )}

          {waitingForOthers && round && (
            <div className="play-status-panel">
              <p>Мем отправлен. Ждём остальных.</p>
              {round.mySubmission && (
                <div className="submitted-preview" style={{ marginTop: "1rem" }}>
                  <div className="submitted-preview-card">
                    <img
                      src={resolveUrl(round.mySubmission.meme.imageUrl)}
                      alt={round.mySubmission.meme.title ?? "Ваш мем"}
                    />
                  </div>
                </div>
              )}
            </div>
          )}

          {showSubmissionGallery && (
            <>
              <MemeGallery
                items={submissionItems}
                selectedId={selectedSubmissionId}
                onSelect={(id) => setSelectedSubmissionId(selectedSubmissionId === id ? null : id)}
              />

              {canLeaderPick && selectedSubmissionId && (
                <button
                  type="button"
                  className="btn play-primary-action"
                  disabled={picking}
                  onClick={handleLeaderPick}
                >
                  {picking ? "Выбираем…" : "Выбрать победителя"}
                </button>
              )}
              {canVote && selectedSubmissionId && (
                <button
                  type="button"
                  className="btn play-primary-action"
                  disabled={picking}
                  onClick={handleVote}
                >
                  {picking ? "Голосуем…" : "Голосовать"}
                </button>
              )}
            </>
          )}

          {nonLeaderWaiting && (
            <p className="play-status-panel">
              Все мемы отправлены. Ждём выбор ведущего {leaderName}.
            </p>
          )}

          {status === "waiting_for_decision" && winnerMode === "vote_only" && !isLeader && !canVote && round?.hasSubmitted && (
            <p className="play-status-panel">
              Голос уже учтён. Ждём остальных.
            </p>
          )}
        </section>

        <aside className={`play-side-panel ${infoOpen ? "play-side-panel-open" : ""}`}>
          <div className="play-side-header">
            <PlayerBadge state={state} playerId={playerId} />
            <button type="button" className="btn-ghost play-side-close" onClick={() => setInfoOpen(false)}>
              Закрыть
            </button>
          </div>
          <ThemeToggleButton />

          <div className="play-side-section">
            <p className="field-label">Счёт</p>
            <div className="play-score-list">
              {[...allPlayers]
                .sort((a, b) => b.score - a.score)
                .map((p) => (
                  <span key={p.id} className={`pill ${p.id === playerId ? "pill-active" : ""}`}>
                    {p.displayName}: {p.score}
                  </span>
                ))}
            </div>
          </div>

          {round && (
            <div className="play-side-section">
              <p className="field-label">Ход раунда</p>
              <SubmissionProgress
                submittedCount={round.submittedCount}
                playerCount={round.playerCount}
                submittedPlayerIds={round.submittedPlayerIds}
                players={allPlayers}
                leaderId={round.leaderPlayerId}
              />
            </div>
          )}

		  {isHost && round && (
            <div className="play-side-section">
			  <p className="field-label">Действия организатора</p>
              {status === "waiting_for_submissions" && (
                <button type="button" className="btn-secondary" onClick={handleSkipWaiting} disabled={skipping}>
                  {skipping ? "Переходим..." : "Следующий этап без ожидания"}
                </button>
              )}
              {status === "waiting_for_decision" && winnerMode === "vote_only" && (
                <button type="button" className="btn-secondary" onClick={handleSkipWaiting} disabled={skipping}>
                  {skipping ? "Переходим..." : "Следующий раунд без ожидания голосов"}
                </button>
              )}
              <div className="play-kick-list">
                {activePlayers
                  .filter((player) => player.id !== playerId)
                  .map((player) => (
                    <button
                      key={player.id}
                      type="button"
                      className="btn-ghost"
                      onClick={() => handleKick(player.id, player.displayName)}
                      disabled={busyPlayerId === player.id}
                    >
                      {busyPlayerId === player.id ? "Убираем..." : `Убрать ${player.displayName}`}
                    </button>
                  ))}
              </div>
            </div>
          )}

          <button type="button" className="btn-secondary" onClick={handleLeave} disabled={leaving}>
            {leaving ? "Выходим..." : "Покинуть игру"}
          </button>
        </aside>
        {infoOpen && <button type="button" className="play-side-backdrop" aria-label="Закрыть меню" onClick={() => setInfoOpen(false)} />}
      </main>
    </div>
  );
};
