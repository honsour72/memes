import React, { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import * as api from "../../api/client";
import * as admin from "../../api/admin";
import { getGuestDisplayName, setGuestDisplayName } from "../../auth/guestName";
import { setStoredPlayerSession } from "../../auth/playerSession";
import { ThemeToggleButton } from "../components/UtilityButtons";

type WinnerMode = "leader_only" | "vote_only";
type SituationTagMode = "only_selected" | "selected_plus_all" | "any";

type CounterInputProps = {
  value: number;
  min: number;
  max: number;
  ariaLabel: string;
  onChange: (value: number) => void;
};

const CounterInput: React.FC<CounterInputProps> = ({ value, min, max, ariaLabel, onChange }) => {
  const [draft, setDraft] = useState(String(value));

  useEffect(() => {
    setDraft(String(value));
  }, [value]);

  const commit = () => {
    const parsed = Number.parseInt(draft, 10);
    if (Number.isNaN(parsed)) {
      setDraft(String(value));
      return;
    }
    const next = Math.min(max, Math.max(min, parsed));
    onChange(next);
    setDraft(String(next));
  };

  return (
    <input
      type="number"
      className="counter-value counter-input"
      min={min}
      max={max}
      value={draft}
      aria-label={ariaLabel}
      onChange={(event) => {
        const nextDraft = event.currentTarget.value;
        setDraft(nextDraft);
        const parsed = Number.parseInt(nextDraft, 10);
        if (!Number.isNaN(parsed) && parsed >= min && parsed <= max) {
          onChange(parsed);
        }
      }}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          event.currentTarget.blur();
        }
      }}
    />
  );
};

export const CreateMatchPage: React.FC = () => {
  const [displayName, setDisplayName] = useState(getGuestDisplayName);
  const [players, setPlayers] = useState(6);
  const [cards, setCards] = useState(6);
  const [usePlaytime, setUsePlaytime] = useState(false);
  const [situations, setSituations] = useState(15);
  const [playtimeMinutes, setPlaytimeMinutes] = useState(20);
  const [winnerMode, setWinnerMode] = useState<WinnerMode>("leader_only");
  const [roundTimeLimitSeconds, setRoundTimeLimitSeconds] = useState(60);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tags, setTags] = useState<admin.Tag[]>([]);
  const [memeTagIds, setMemeTagIds] = useState<string[]>([]);
  const [situationTagIds, setSituationTagIds] = useState<string[]>([]);
  const [situationTagMode, setSituationTagMode] = useState<SituationTagMode>("only_selected");
  const [tagsInitialized, setTagsInitialized] = useState(false);
  const [memeTagPickerOpen, setMemeTagPickerOpen] = useState(false);
  const [situationTagPickerOpen, setSituationTagPickerOpen] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    admin
      .listPublicTags({ filterable: true })
      .then((list) => {
        const defaultMemeTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "meme" || t.appliesTo === "both"))
          .map((t) => t.id);
        const defaultSituationTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "situation" || t.appliesTo === "both"))
          .map((t) => t.id);
        setTags(list);
        setMemeTagIds(defaultMemeTags);
        setSituationTagIds(defaultSituationTags);
        if (defaultSituationTags.length === 0) {
          setSituationTagMode("any");
        }
      })
      .catch(() => setTags([]))
      .finally(() => setTagsInitialized(true));
  }, []);

  const toggleMemeTag = (id: string) => {
    setMemeTagIds((prev) =>
      prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id],
    );
  };

  const toggleSituationTag = (id: string) => {
    setSituationTagIds((prev) =>
      prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id],
    );
  };

  const pickRandomTags = () => {
    if (tags.length === 0) return;
    const pickFor = (pool: admin.Tag[]) => {
      const shuffled = [...pool].sort(() => Math.random() - 0.5);
      const playableAnchor = shuffled.find((tag) => tag.slug === "work-safe") ?? shuffled.find((tag) => tag.isSafeDefault);
      const randomPool = playableAnchor ? shuffled.filter((tag) => tag.id !== playableAnchor.id) : shuffled;
      return playableAnchor
        ? [
            playableAnchor.id,
            ...randomPool.slice(0, Math.min(2, randomPool.length)).map((tag) => tag.id),
          ]
        : shuffled.slice(0, Math.max(1, Math.min(3, shuffled.length))).map((tag) => tag.id);
    };
    setMemeTagIds(pickFor(memeTags));
    setSituationTagIds(pickFor(situationTags));
  };

  const memeTags = tags.filter((tag) => tag.appliesTo === "meme" || tag.appliesTo === "both");
  const situationTags = tags.filter((tag) => tag.appliesTo === "situation" || tag.appliesTo === "both");
  const selectedMemeTags = memeTags.filter((tag) => memeTagIds.includes(tag.id));
  const selectableMemeTags = memeTags.filter((tag) => !memeTagIds.includes(tag.id));
  const selectedSituationTags = situationTags.filter((tag) => situationTagIds.includes(tag.id));
  const selectableSituationTags = situationTags.filter((tag) => !situationTagIds.includes(tag.id));
  const situationModeLabels: Record<SituationTagMode, string> = {
    only_selected: "Только выбранные по тегам",
    selected_plus_all: "Выбранные по тегам + все",
    any: "Любые ситуации",
  };
  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setCreating(true);

    try {
      const organizerName = displayName.trim();
      if (!organizerName) {
        throw new Error("Введите имя организатора");
      }
      if (situationTagMode === "only_selected" && situationTagIds.length === 0) {
        throw new Error("Выберите хотя бы один тег ситуации или смените режим ситуаций");
      }
      const body: Parameters<typeof api.createMatch>[0] = {
        displayName: organizerName,
        maxPlayers: players,
        cardHandSize: cards,
        limitType: usePlaytime ? "playtime" : "situations",
        winnerMode,
        roundTimeLimitSeconds,
        allowedTagIds: memeTagIds,
        memeTagIds,
        situationTagIds,
        situationTagMode,
      };
      if (usePlaytime) {
        body.timeLimitMinutes = playtimeMinutes;
      } else {
        body.situationLimit = situations;
      }

      const data = await api.createMatch(body);
      setGuestDisplayName(organizerName);
      setStoredPlayerSession(data.match.code, {
        playerId: data.player.id,
        token: data.playerToken,
      });
      navigate(`/match/${data.match.code}/lobby`, { replace: true });
    } catch (err: any) {
      setError(err?.message ?? "Не удалось создать игру");
    } finally {
      setCreating(false);
    }
  };

  const setPlayersClamped = (n: number) => {
    setPlayers(Math.min(10, Math.max(2, n)));
  };

  const setCardsClamped = (n: number) => {
    setCards(Math.min(12, Math.max(3, n)));
  };

  const setSituationsClamped = (n: number) => {
    setSituations(Math.min(100, Math.max(5, n)));
  };

  const setPlaytimeMinutesClamped = (n: number) => {
    setPlaytimeMinutes(Math.min(60, Math.max(3, n)));
  };

  return (
    <div className="app-shell create-page animate-fade-in">
      <main className="app-main animate-fade-in-up animate-slow">
        <section className="card create-card">
          <header className="card-header">
            <div>
              <p className="play-kicker">Новая комната</p>
              <h1 className="card-title">Создать игру</h1>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">
                ← На главную
              </Link>
              <ThemeToggleButton />
            </div>
          </header>

          <form className="create-form" onSubmit={handleCreate} noValidate>
            <div className="field create-name-field">
              <label className="field-label" htmlFor="organizer-name">Имя организатора</label>
              <input
                id="organizer-name"
                type="text"
                className="field-input"
                value={displayName}
                onChange={(event) => setDisplayName(event.currentTarget.value)}
                maxLength={50}
                required
                autoComplete="nickname"
              />
            </div>

            <div className="create-basic-settings">
              <div className="create-player-control">
                <p className="field-label">Количество игроков</p>
                <div className="create-primary-controls">
                <button
                  type="button"
                  className="btn-secondary counter-button"
                  aria-label="Уменьшить количество игроков"
                  onClick={() => setPlayersClamped(players - 1)}
                  disabled={players <= 2}
                >
                  −
                </button>
                <CounterInput
                  value={players}
                  min={2}
                  max={10}
                  ariaLabel="Количество игроков"
                  onChange={setPlayersClamped}
                />
                <button
                  type="button"
                  className="btn-secondary counter-button"
                  aria-label="Увеличить количество игроков"
                  onClick={() => setPlayersClamped(players + 1)}
                  disabled={players >= 10}
                >
                  +
                </button>
                </div>
              </div>
              <div className="create-player-control">
                <p className="field-label">Мемов на руке</p>
                <div className="counter-row">
                  <button type="button" className="btn-secondary counter-button" aria-label="Уменьшить число карт" onClick={() => setCardsClamped(cards - 1)} disabled={cards <= 3}>−</button>
                  <CounterInput value={cards} min={3} max={12} ariaLabel="Мемов на руке" onChange={setCardsClamped} />
                  <button type="button" className="btn-secondary counter-button" aria-label="Увеличить число карт" onClick={() => setCardsClamped(cards + 1)} disabled={cards >= 12}>+</button>
                </div>
              </div>

              <div className="field create-duration-control">
                <span className="field-label">Продолжительность игры</span>
                <div className="pill-row">
                  <button type="button" className={`pill ${!usePlaytime ? "pill-active" : ""}`} onClick={() => setUsePlaytime(false)}>По ситуациям</button>
                  <button type="button" className={`pill ${usePlaytime ? "pill-active" : ""}`} onClick={() => setUsePlaytime(true)}>По времени</button>
                </div>
                {!usePlaytime ? (
                  <div className="field-inline">
                    <div className="counter-row">
                      <button type="button" className="btn-secondary counter-button" aria-label="Уменьшить число раундов" onClick={() => setSituationsClamped(situations - 1)} disabled={situations <= 5}>−</button>
                      <CounterInput value={situations} min={5} max={100} ariaLabel="Количество ситуаций" onChange={setSituationsClamped} />
                      <button type="button" className="btn-secondary counter-button" aria-label="Увеличить число раундов" onClick={() => setSituationsClamped(situations + 1)} disabled={situations >= 100}>+</button>
                    </div>
                    <span className="field-inline-suffix">раундов</span>
                  </div>
                ) : (
                  <div className="field-inline">
                    <div className="counter-row">
                      <button type="button" className="btn-secondary counter-button" aria-label="Уменьшить длительность игры" onClick={() => setPlaytimeMinutesClamped(playtimeMinutes - 1)} disabled={playtimeMinutes <= 3}>−</button>
                      <CounterInput value={playtimeMinutes} min={3} max={60} ariaLabel="Продолжительность в минутах" onChange={setPlaytimeMinutesClamped} />
                      <button type="button" className="btn-secondary counter-button" aria-label="Увеличить длительность игры" onClick={() => setPlaytimeMinutesClamped(playtimeMinutes + 1)} disabled={playtimeMinutes >= 60}>+</button>
                    </div>
                    <span className="field-inline-suffix">минут</span>
                  </div>
                )}
              </div>
            </div>

            <details className="additional-settings-panel">
              <summary>Дополнительные настройки</summary>
              <div className="additional-settings-grid">
                <div className="create-settings-col">
                  <div className="field">
                    <label className="field-label" htmlFor="round-time-limit">Время на раунд</label>
                    <select id="round-time-limit" className="field-select" value={roundTimeLimitSeconds} onChange={(event) => setRoundTimeLimitSeconds(Number(event.currentTarget.value))}>
                      <option value={0}>Без таймера</option>
                      {[30, 60, 90, 120, 180].map((seconds) => <option key={seconds} value={seconds}>{seconds} секунд</option>)}
                    </select>
                    <span className="field-help">После сигнала можно продолжить играть.</span>
                  </div>
                  <div className="field">
                    <label className="field-label">Как выбирается победитель</label>
                    <div className="pill-row">
                      <button type="button" className={`pill ${winnerMode === "leader_only" ? "pill-active" : ""}`} onClick={() => setWinnerMode("leader_only")}>Только ведущий</button>
                      <button type="button" className={`pill ${winnerMode === "vote_only" ? "pill-active" : ""}`} onClick={() => setWinnerMode("vote_only")}>Только голосование</button>
                    </div>
                  </div>
                </div>

                <div className="create-settings-col">
                  {tagsInitialized && tags.length > 0 && (
                    <>
                      <div className="field">
                        <label className="field-label">Режим ситуаций</label>
                        <div className="pill-row">
                          {(["any", "only_selected", "selected_plus_all"] as SituationTagMode[]).map((mode) => (
                            <button
                              key={mode}
                              type="button"
                              className={`pill ${situationTagMode === mode ? "pill-active" : ""}`}
                              onClick={() => setSituationTagMode(mode)}
                            >
                              {situationModeLabels[mode]}
                            </button>
                          ))}
                        </div>
                      </div>

                      <div className="field">
                        <label className="field-label">Теги ситуаций</label>
                        <div className="tag-picker">
                          <div className="selected-tags">
                            {selectedSituationTags.length > 0
                              ? selectedSituationTags.map((t) => (
                                  <button key={t.id} type="button" className="pill pill-active tag-pill" onClick={() => toggleSituationTag(t.id)} title={`Убрать тег ${t.label}`}>
                                    <span>{t.label}</span>
                                    <span className="tag-pill-remove" aria-hidden="true">×</span>
                                  </button>
                                ))
                              : <span className="muted">Теги не выбраны</span>}
                          </div>
                          <button type="button" className="btn-icon" aria-label="Добавить тег ситуации" onClick={() => setSituationTagPickerOpen((open) => !open)}>+</button>
                        </div>
                        {situationTagPickerOpen && (
                          <select className="field-select tag-select" value="" onChange={(e) => {
                            if (!e.target.value) return;
                            toggleSituationTag(e.target.value);
                            setSituationTagPickerOpen(false);
                          }}>
                            <option value="">Выберите тег</option>
                            {selectableSituationTags.map((tag) => <option key={tag.id} value={tag.id}>{tag.label}</option>)}
                          </select>
                        )}
                      </div>

                      <div className="field">
                        <label className="field-label">Теги мемов</label>
                        <div className="tag-picker">
                          <div className="selected-tags">
                            {selectedMemeTags.length > 0
                              ? selectedMemeTags.map((t) => (
                                  <button key={t.id} type="button" className="pill pill-active tag-pill" onClick={() => toggleMemeTag(t.id)} title={`Убрать тег ${t.label}`}>
                                    <span>{t.label}</span>
                                    <span className="tag-pill-remove" aria-hidden="true">×</span>
                                  </button>
                                ))
                              : <span className="muted">Теги не выбраны</span>}
                          </div>
                          <button type="button" className="btn-icon" aria-label="Добавить тег" onClick={() => setMemeTagPickerOpen((open) => !open)}>+</button>
                        </div>
                        {memeTagPickerOpen && (
                          <select className="field-select tag-select" value="" onChange={(e) => {
                            if (!e.target.value) return;
                            toggleMemeTag(e.target.value);
                            setMemeTagPickerOpen(false);
                          }}>
                            <option value="">Выберите тег</option>
                            {selectableMemeTags.map((tag) => <option key={tag.id} value={tag.id}>{tag.label}</option>)}
                          </select>
                        )}
                      </div>

                      <div className="tag-actions">
                        <button type="button" className="btn-secondary" onClick={pickRandomTags}>Выбрать случайные теги</button>
                      </div>
                    </>
                  )}
                </div>
              </div>
            </details>

            <button type="submit" className="btn create-submit" disabled={creating}>
              {creating ? "Создаём..." : "Создать игру"}
            </button>

            {error && (
              <p className="field-help form-error" role="alert">
                {error}
              </p>
            )}

          </form>
        </section>
      </main>
    </div>
  );
};
